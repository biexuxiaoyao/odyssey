package noveldomain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ChapterContext holds a previous chapter's text for style continuity injection.
type ChapterContext struct {
	Number int
	Text   string
}

// APILLM calls a remote LLM API (OpenAI-compatible) to generate chapter prose.
// Uses DEEPSEEK_API_KEY / WORLD_ENGINE_LLM_API_KEY from environment.
// Base URL defaults to https://api.deepseek.com/v1, configurable via
// WORLD_ENGINE_LLM_BASE_URL env var.
type APILLM struct {
	apiKey           string
	baseURL          string
	model            string
	client           *http.Client
	PreviousChapters []ChapterContext // text of N-1, N-2 chapters for continuity
}

// NewAPILLM creates a new APILLM from environment configuration.
// Priority: WORLD_ENGINE_LLM env vars > DEEPSEEK_API_KEY env var.
func NewAPILLM() *APILLM {
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	baseURL := os.Getenv("WORLD_ENGINE_LLM_BASE_URL")
	model := os.Getenv("WORLD_ENGINE_LLM_MODEL")

	if apiKey == "" {
		apiKey = os.Getenv("WORLD_ENGINE_LLM_API_KEY")
	}
	if apiKey == "" {
		// Fallback to macOS Keychain (deepseek entry)
		if data, err := exec.Command("security", "find-generic-password", "-s", "deepseek", "-w").Output(); err == nil {
			apiKey = strings.TrimSpace(string(data))
		}
	}
	if baseURL == "" {
		baseURL = "https://api.deepseek.com/v1"
	}
	if model == "" {
		model = "deepseek-v4-pro"
	}
	// Ensure baseURL ends with /chat/completions
	baseURL = strings.TrimRight(baseURL, "/")
	if !strings.HasSuffix(baseURL, "/chat/completions") {
		if !strings.HasSuffix(baseURL, "/v1") {
			baseURL += "/v1"
		}
		baseURL += "/chat/completions"
	}

	return &APILLM{
		apiKey:  apiKey,
		baseURL: baseURL,
		model:   model,
		client: &http.Client{
			Timeout: 900 * time.Second, // 5min for long generation segments
		},
	}
}

// chatMessage represents a message in the OpenAI chat format.
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatRequest is the request body for OpenAI-compatible chat completions.
type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature,omitempty"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
}

// chatResponse is the response from OpenAI-compatible chat completions.
type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// defaultNovelSystemPrompt is the system prompt for chapter prose generation.
const defaultNovelSystemPrompt = `你是一位中文小说作家，风格受余华和张爱玲影响。
写作要求：
- 使用克制、感官化的短句
- 通过细节和动作传达情感，不直接描写心理活动
- 保留足够的留白
- 用精确的感官描写（视觉、嗅觉、触觉、听觉）
- 不写'命运'、'她不知道这将是'等全知视角句子
- 不写'她几乎想起来了'等模糊心理
- 歌词引用不超过一行
- 保持叙事克制，不要过度渲染情绪
`

// doGenerate performs the actual LLM API call without retry logic.
func (a *APILLM) doGenerate(ctx context.Context, systemPrompt, prompt string) (string, error) {

	messages := []chatMessage{
		{Role: "system", Content: systemPrompt},
	}

	// Inject previous chapter text for style/tone continuity (OD-02).
	// Up to 2 previous chapters, each truncated to ~2000 Chinese characters.
	for _, prev := range a.PreviousChapters {
		runes := []rune(prev.Text)
		const maxChars = 2000
		truncated := prev.Text
		if len(runes) > maxChars {
			truncated = string(runes[:maxChars]) + "\n…[截断]"
		}
		messages = append(messages, chatMessage{
			Role:    "assistant",
			Content: fmt.Sprintf("[前文 第%d章]\n%s", prev.Number, truncated),
		})
	}
	// Clear after use so subsequent calls don't accumulate stale context.
	a.PreviousChapters = nil

	messages = append(messages, chatMessage{Role: "user", Content: prompt})

	body := chatRequest{
		Model:       a.model,
		Messages:    messages,
		Temperature: 0.7,
		MaxTokens:   32000,
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("APILLM: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", a.baseURL, bytes.NewReader(jsonBody))
	if err != nil {
		return "", fmt.Errorf("APILLM: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)

	resp, err := a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("APILLM: do request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("APILLM: read response: %w", err)
	}

	if resp.StatusCode != 200 {
		return "", fmt.Errorf("APILLM: API error (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	var chatResp chatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return "", fmt.Errorf("APILLM: unmarshal response: %w", err)
	}

	if chatResp.Error != nil {
		return "", fmt.Errorf("APILLM: API error: %s", chatResp.Error.Message)
	}

	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("APILLM: no choices in response")
	}

	text := chatResp.Choices[0].Message.Content
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("APILLM: empty response")
	}

	return text, nil
}

// Generate calls the LLM API with the default novel-writing system prompt.
// Implements transparent retry with exponential backoff (max 2 retries).
func (a *APILLM) Generate(ctx context.Context, prompt string) (string, error) {
	return a.GenerateWithSystemPrompt(ctx, defaultNovelSystemPrompt, prompt)
}

// GenerateWithSystemPrompt calls the LLM API with a custom system prompt.
// Implements transparent retry with exponential backoff (max 2 retries).
func (a *APILLM) GenerateWithSystemPrompt(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	const maxRetries = 2
	const baseDelay = 2 * time.Second

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			delay := baseDelay * time.Duration(1<<(attempt-1))
			fmt.Printf("⚠️  APILLM: attempt %d/%d failed: %v — retrying in %v\n", attempt+1, maxRetries+1, lastErr, delay)
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return "", fmt.Errorf("APILLM: retry cancelled: %w", ctx.Err())
			}
		}

		result, err := a.doGenerate(ctx, systemPrompt, userPrompt)
		if err == nil {
			return result, nil
		}
		lastErr = err
	}

	return "", fmt.Errorf("APILLM: failed after %d retries: %w", maxRetries, lastErr)
}
