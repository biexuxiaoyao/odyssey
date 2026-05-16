package retry

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/plugins"
)

const PluginID = "example.retry"

// Config 定义重试插件配置
type Config struct {
	// MaxRetries 是最大重试次数
	MaxRetries int

	// InitialBackoff 是初始退避时间
	InitialBackoff time.Duration

	// MaxBackoff 是最大退避时间
	MaxBackoff time.Duration

	// BackoffMultiplier 是退避乘数
	BackoffMultiplier float64

	// RetryableErrors 是可重试的错误模式（简化示例）
	RetryableErrors []string
}

// DefaultConfig 返回默认配置
func DefaultConfig() Config {
	return Config{
		MaxRetries:        3,
		InitialBackoff:    100 * time.Millisecond,
		MaxBackoff:        30 * time.Second,
		BackoffMultiplier: 2.0,
		RetryableErrors:   []string{},
	}
}

// Plugin 实现带重试逻辑的任务执行
type Plugin struct {
	config    Config
	inner     plugins.Plugin
	attempts  map[string]int
	lastError map[string]error
}

// NewPlugin 创建新的重试包装插件
// inner 参数是要包装的实际插件
func NewPlugin(inner plugins.Plugin, config Config) *Plugin {
	if config.MaxRetries == 0 {
		config = DefaultConfig()
	}

	plugin := &Plugin{
		config:    config,
		inner:     inner,
		attempts:  make(map[string]int),
		lastError: make(map[string]error),
	}
	plugins.Register(plugin)
	return plugin
}

func (p *Plugin) Manifest() plugins.Manifest {
	innerManifest := p.inner.Manifest()
	return plugins.Manifest{
		ID:          PluginID + "." + innerManifest.ID,
		Name:        "Retry Wrapper for " + innerManifest.Name,
		Version:     "0.1.0",
		Description: fmt.Sprintf("自动重试包装器（最多 %d 次重试）", p.config.MaxRetries),
	}
}

func (p *Plugin) Definition() fsm.Definition {
	innerDef := p.inner.Definition()

	// 构建增强的状态机定义，添加重试相关状态
	states := append([]string{}, innerDef.States...)
	states = append(states, "retry_delay", "max_retries_exceeded")

	// 复制原始转换
	transitions := make([]fsm.Transition, len(innerDef.Transitions))
	copy(transitions, innerDef.Transitions)

	// 添加重试相关转换
	for _, state := range innerDef.States {
		if state != innerDef.InitialState && state != "completed" && state != "failed" {
			// 从任何中间状态可以进入重试延迟
			transitions = append(transitions, fsm.Transition{
				From:    state,
				To:      "retry_delay",
				Trigger: "retry_needed",
			})
		}
	}

	// 从重试延迟返回初始状态或达到最大重试
	transitions = append(transitions,
		fsm.Transition{From: "retry_delay", To: innerDef.InitialState, Trigger: "retry"},
		fsm.Transition{From: "retry_delay", To: "max_retries_exceeded", Trigger: "give_up"},
	)

	return fsm.Definition{
		InitialState: innerDef.InitialState,
		States:       states,
		Transitions:  transitions,
	}
}

func (p *Plugin) Execute(ctx context.Context, execCtx plugins.ExecutionContext) error {
	taskKey := execCtx.TaskID + ":" + execCtx.State

	switch execCtx.State {
	case "retry_delay":
		return p.handleRetryDelay(taskKey, execCtx)

	case "max_retries_exceeded":
		return p.handleMaxRetriesExceeded(taskKey)

	default:
		// 执行内部插件
		err := p.inner.Execute(ctx, execCtx)
		if err == nil {
			// 成功，重置尝试计数
			delete(p.attempts, taskKey)
			delete(p.lastError, taskKey)
			return nil
		}

		// 失败，记录错误
		p.lastError[taskKey] = err

		// 检查是否应该重试
		if p.shouldRetry(taskKey, err) {
			p.attempts[taskKey]++
			// 返回错误，但状态机会转换到 retry_delay 状态
			return fmt.Errorf("attempt %d failed: %w", p.attempts[taskKey], err)
		}

		// 不应该重试，直接返回错误
		return err
	}
}

func (p *Plugin) handleRetryDelay(taskKey string, execCtx plugins.ExecutionContext) error {
	attempt := p.attempts[taskKey]

	// 计算退避时间
	backoff := p.calculateBackoff(attempt)

	// 在实际实现中，这里应该由调度器处理延迟
	// 简化示例：直接返回，让状态机处理转换
	_ = backoff

	// 检查是否超过最大重试次数
	if attempt >= p.config.MaxRetries {
		return fmt.Errorf("max retries exceeded")
	}

	return nil
}

func (p *Plugin) handleMaxRetriesExceeded(taskKey string) error {
	lastErr := p.lastError[taskKey]
	if lastErr != nil {
		return fmt.Errorf("max retries exceeded, last error: %w", lastErr)
	}
	return fmt.Errorf("max retries exceeded")
}

func (p *Plugin) shouldRetry(taskKey string, err error) bool {
	// 检查当前尝试次数
	if p.attempts[taskKey] >= p.config.MaxRetries {
		return false
	}

	// 这里可以添加更复杂的错误检查逻辑
	// 例如检查错误类型是否可重试

	return true
}

func (p *Plugin) calculateBackoff(attempt int) time.Duration {
	if attempt <= 0 {
		return 0
	}

	backoff := float64(p.config.InitialBackoff)
	for i := 1; i < attempt; i++ {
		backoff *= p.config.BackoffMultiplier
	}

	if backoff > float64(p.config.MaxBackoff) {
		return p.config.MaxBackoff
	}

	return time.Duration(backoff)
}

// GetAttemptCount 获取任务的当前尝试次数
func (p *Plugin) GetAttemptCount(taskID string) int {
	count := 0
	for key, val := range p.attempts {
		if len(key) > len(taskID) && key[:len(taskID)] == taskID {
			if val > count {
				count = val
			}
		}
	}
	return count
}

// ParseRetryConfig 从输入参数解析重试配置
func ParseRetryConfig(input map[string]string) Config {
	config := DefaultConfig()

	if maxRetries, ok := input["max_retries"]; ok {
		if n, err := strconv.Atoi(maxRetries); err == nil && n > 0 {
			config.MaxRetries = n
		}
	}

	if backoff, ok := input["initial_backoff_ms"]; ok {
		if ms, err := strconv.Atoi(backoff); err == nil && ms > 0 {
			config.InitialBackoff = time.Duration(ms) * time.Millisecond
		}
	}

	return config
}
