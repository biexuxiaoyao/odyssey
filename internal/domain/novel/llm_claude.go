package noveldomain

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ClaudeCodeLLM uses claude-model wrapper to route generation through
// deepseek-reasoner via the Claude API.
// Command: cat prompt | claude-model deepseek deepseek-reasoner -p
type ClaudeCodeLLM struct{}

func NewClaudeCodeLLM() *ClaudeCodeLLM {
	return &ClaudeCodeLLM{}
}

func (c *ClaudeCodeLLM) Generate(ctx context.Context, prompt string) (string, error) {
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

	tmpFile, err := os.CreateTemp("", "claude-prompt-*.txt")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.WriteString(fullPrompt); err != nil {
		tmpFile.Close()
		os.Remove(tmpPath)
		return "", fmt.Errorf("write temp file: %w", err)
	}
	tmpFile.Close()
	defer os.Remove(tmpPath)

	// Use claude-model wrapper to route through deepseek-reasoner
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c",
		fmt.Sprintf("cat '%s' | /Users/xuyao/Projects/bin/claude-model deepseek deepseek-reasoner -p --allow-dangerously-skip-permissions", tmpPath))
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
