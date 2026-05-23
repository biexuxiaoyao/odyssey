package noveldomain

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// ClaudeCodeLLM uses the claude CLI (Claude Code) as a prose generation backend.
// It calls `claude -p` in print mode with the chapter prompt,
// captures the output, and returns it as generated text.
type ClaudeCodeLLM struct {
	binPath string
}

// NewClaudeCodeLLM creates a new ClaudeCodeLLM.
// If binPath is empty, it looks for "claude" on PATH.
func NewClaudeCodeLLM() *ClaudeCodeLLM {
	return &ClaudeCodeLLM{}
}

// Generate calls claude -p with the chapter prompt and returns generated text.
func (c *ClaudeCodeLLM) Generate(ctx context.Context, prompt string) (string, error) {
	// Build the full prompt for Claude Code
	systemInstr := `你是一位中文小说作家，风格受余华和张爱玲影响。
写作要求：
- 使用克制、感官化的短句
- 通过细节和动作传达情感，不直接描写心理活动
- 保留足够的留白
- 用精确的感官描写（视觉、嗅觉、触觉、听觉）
- 不写'命运'、'她不知道这将是'等全知视角句子
- 不写'她几乎想起来了'等模糊心理
- 歌词引用不超过一行
- 保持叙事克制，不要过度渲染情绪

请根据以下提示写出本章正文。`

	fullPrompt := systemInstr + "\n\n---\n\n" + prompt

	// Use claude -p (print mode) to generate the chapter
	cmd := exec.CommandContext(ctx, "claude", "-p", fullPrompt)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		stderrStr := stderr.String()
		if stderrStr != "" {
			return "", fmt.Errorf("ClaudeCodeLLM: %w (stderr: %s)", err, stderrStr)
		}
		return "", fmt.Errorf("ClaudeCodeLLM: %w", err)
	}

	text := strings.TrimSpace(stdout.String())
	if text == "" {
		return "", fmt.Errorf("ClaudeCodeLLM: empty output")
	}

	return text, nil
}
