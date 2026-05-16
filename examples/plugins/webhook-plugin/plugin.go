package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/plugins"
)

const PluginID = "example.webhook"

// Config 定义 webhook 插件配置
type Config struct {
	// WebhookURL 是接收通知的目标 URL
	WebhookURL string

	// Timeout 是 HTTP 请求超时时间
	Timeout time.Duration

	// RetryCount 是失败时的重试次数
	RetryCount int

	// Headers 是发送 webhook 时附加的 HTTP 头
	Headers map[string]string
}

// Plugin 实现 webhook 通知功能
type Plugin struct {
	config Config
	client *http.Client
}

// NewPlugin 创建新的 webhook 插件实例
func NewPlugin(config Config) *Plugin {
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}
	if config.RetryCount == 0 {
		config.RetryCount = 3
	}

	plugin := &Plugin{
		config: config,
		client: &http.Client{
			Timeout: config.Timeout,
		},
	}
	plugins.Register(plugin)
	return plugin
}

func (p *Plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          PluginID,
		Name:        "Webhook Notifier",
		Version:     "0.1.0",
		Description: "发送 webhook 通知的 Odyssey 插件，支持重试和自定义头。",
	}
}

func (p *Plugin) Definition() fsm.Definition {
	return fsm.Definition{
		InitialState: "pending",
		States:       []string{"pending", "preparing", "sending", "retrying", "completed", "failed"},
		Transitions: []fsm.Transition{
			{From: "pending", To: "preparing", Trigger: "prepare"},
			{From: "preparing", To: "sending", Trigger: "send"},
			{From: "sending", To: "completed", Trigger: "success"},
			{From: "sending", To: "retrying", Trigger: "retry"},
			{From: "retrying", To: "sending", Trigger: "resend"},
			{From: "retrying", To: "failed", Trigger: "max_retries_exceeded"},
		},
	}
}

// WebhookPayload 是发送的 webhook 数据
type WebhookPayload struct {
	TaskID    string            `json:"task_id"`
	State     string            `json:"state"`
	Timestamp time.Time         `json:"timestamp"`
	Data      map[string]string `json:"data,omitempty"`
}

func (p *Plugin) Execute(ctx context.Context, execCtx plugins.ExecutionContext) error {
	switch execCtx.State {
	case "pending":
		// 初始化状态，无需操作
		return nil

	case "preparing":
		// 准备 webhook 数据
		return p.prepareWebhook(execCtx)

	case "sending":
		// 发送 webhook 请求
		return p.sendWebhook(ctx, execCtx)

	case "retrying":
		// 重试逻辑在状态机中处理
		return nil

	case "completed", "failed":
		// 终态，无需操作
		return nil

	default:
		return fmt.Errorf("webhook plugin: unknown state %s", execCtx.State)
	}
}

func (p *Plugin) prepareWebhook(execCtx plugins.ExecutionContext) error {
	// 验证 webhook URL
	if p.config.WebhookURL == "" {
		return fmt.Errorf("webhook URL is required")
	}
	return nil
}

func (p *Plugin) sendWebhook(ctx context.Context, execCtx plugins.ExecutionContext) error {
	// 构建 payload
	payload := WebhookPayload{
		TaskID:    execCtx.TaskID,
		State:     execCtx.State,
		Timestamp: time.Now().UTC(),
		Data:      execCtx.Input,
	}

	// 序列化为 JSON
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal webhook payload: %w", err)
	}

	// 创建请求
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.config.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to create webhook request: %w", err)
	}

	// 设置默认头
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Odyssey-Plugin", PluginID)
	req.Header.Set("X-Odyssey-Task-ID", execCtx.TaskID)

	// 添加自定义头
	for key, value := range p.config.Headers {
		req.Header.Set(key, value)
	}

	// 发送请求
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook request failed: %w", err)
	}
	defer resp.Body.Close()

	// 检查响应状态
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned non-success status: %d", resp.StatusCode)
	}

	return nil
}

// DefaultPlugin 是默认配置的 webhook 插件实例
// 可以通过 build tag 或 init 函数注册
var DefaultPlugin *Plugin

func init() {
	// 注意：实际使用时需要在配置中提供 WebhookURL
	// 这里仅作为示例，不自动注册
}
