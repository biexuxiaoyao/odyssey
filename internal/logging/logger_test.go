package logging

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestLoggerLevels(t *testing.T) {
	var buf bytes.Buffer
	logger := New(
		WithOutput(&buf),
		WithLevel(DebugLevel),
	)

	tests := []struct {
		name     string
		logFunc  func(string, ...Field)
		msg      string
		expected string
	}{
		{
			name:     "debug",
			logFunc:  logger.Debug,
			msg:      "debug message",
			expected: "debug",
		},
		{
			name:     "info",
			logFunc:  logger.Info,
			msg:      "info message",
			expected: "info",
		},
		{
			name:     "warn",
			logFunc:  logger.Warn,
			msg:      "warn message",
			expected: "warn",
		},
		{
			name:     "error",
			logFunc:  logger.Error,
			msg:      "error message",
			expected: "error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf.Reset()
			tt.logFunc(tt.msg)
			output := buf.String()
			if !strings.Contains(output, tt.expected) {
				t.Errorf("expected output to contain %q, got %q", tt.expected, output)
			}
			if !strings.Contains(output, tt.msg) {
				t.Errorf("expected output to contain %q, got %q", tt.msg, output)
			}
		})
	}
}

func TestLoggerWithFields(t *testing.T) {
	var buf bytes.Buffer
	logger := New(
		WithOutput(&buf),
		WithLevel(InfoLevel),
	)

	logger.Info("test message",
		String("key1", "value1"),
		Int("key2", 42),
		TaskID("task-123"),
	)

	output := buf.String()
	if !strings.Contains(output, "key1=value1") {
		t.Errorf("expected output to contain key1=value1, got %q", output)
	}
	if !strings.Contains(output, "task_id=task-123") {
		t.Errorf("expected output to contain task_id, got %q", output)
	}
}

func TestLoggerWith(t *testing.T) {
	var buf bytes.Buffer
	logger := New(
		WithOutput(&buf),
		WithLevel(InfoLevel),
	)

	childLogger := logger.With(
		String("service", "test-service"),
		TaskID("task-456"),
	)

	childLogger.Info("child message")

	output := buf.String()
	if !strings.Contains(output, "service=test-service") {
		t.Errorf("expected output to contain service, got %q", output)
	}
	if !strings.Contains(output, "task_id=task-456") {
		t.Errorf("expected output to contain task_id, got %q", output)
	}
}

func TestLoggerLevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	logger := New(
		WithOutput(&buf),
		WithLevel(WarnLevel),
	)

	// Debug 和 Info 应该被过滤
	logger.Debug("debug message")
	logger.Info("info message")
	if buf.Len() > 0 {
		t.Errorf("expected no output for filtered levels, got %q", buf.String())
	}

	// Warn 和 Error 应该被记录
	logger.Warn("warn message")
	if !strings.Contains(buf.String(), "warn") {
		t.Errorf("expected warn message, got %q", buf.String())
	}
}

func TestJSONFormatter(t *testing.T) {
	var buf bytes.Buffer
	logger := New(
		WithOutput(&buf),
		WithLevel(InfoLevel),
		WithJSONFormatter(),
	)

	logger.Info("test message", TaskID("task-789"))

	output := buf.String()
	if !strings.Contains(output, `"message":"test message"`) {
		t.Errorf("expected JSON formatted message, got %q", output)
	}
	if !strings.Contains(output, `"task_id":"task-789"`) {
		t.Errorf("expected task_id in JSON, got %q", output)
	}
}

func TestLevelPriority(t *testing.T) {
	tests := []struct {
		level    Level
		priority int
	}{
		{DebugLevel, 0},
		{InfoLevel, 1},
		{WarnLevel, 2},
		{ErrorLevel, 3},
		{FatalLevel, 4},
	}

	for _, tt := range tests {
		if levelPriority[tt.level] != tt.priority {
			t.Errorf("level %s expected priority %d, got %d", tt.level, tt.priority, levelPriority[tt.level])
		}
	}
}

func TestMemoryAggregator(t *testing.T) {
	agg := NewMemoryAggregator(
		WithWindowSize(time.Second),
		WithMaxEntries(100),
	)

	ctx := context.Background()
	if err := agg.Start(ctx); err != nil {
		t.Fatalf("failed to start aggregator: %v", err)
	}
	defer agg.Stop()

	// 提交一些日志条目
	for i := 0; i < 10; i++ {
		entry := Entry{
			Timestamp: time.Now().UTC(),
			Level:     InfoLevel,
			Message:   "test message",
			TaskID:    "task-1",
		}
		if err := agg.Submit(entry); err != nil {
			t.Fatalf("failed to submit entry: %v", err)
		}
	}

	// 查询日志
	results, err := agg.Query(ctx, Filter{
		TaskID: "task-1",
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("failed to query: %v", err)
	}

	if len(results) == 0 {
		t.Error("expected some results, got none")
	}

	// 检查统计信息
	stats := agg.GetStats()
	if stats.TotalEntries != 10 {
		t.Errorf("expected 10 entries, got %d", stats.TotalEntries)
	}
}

func TestMemoryAggregatorFiltering(t *testing.T) {
	agg := NewMemoryAggregator()
	ctx := context.Background()
	agg.Start(ctx)
	defer agg.Stop()

	// 提交不同级别的日志
	levels := []Level{DebugLevel, InfoLevel, WarnLevel, ErrorLevel}
	for i, level := range levels {
		entry := Entry{
			Timestamp: time.Now().UTC(),
			Level:     level,
			Message:   "message " + string(level),
			TaskID:    "task-" + string(rune('A'+i)),
		}
		agg.Submit(entry)
	}

	// 按级别过滤
	results, err := agg.Query(ctx, Filter{
		Level: WarnLevel,
	})
	if err != nil {
		t.Fatalf("failed to query: %v", err)
	}

	// 应该只返回 Warn 和更高级别的日志
	for _, r := range results {
		if levelPriority[r.Level] < levelPriority[WarnLevel] {
			t.Errorf("expected level >= warn, got %s", r.Level)
		}
	}
}

func TestRuntimeLogger(t *testing.T) {
	var buf bytes.Buffer
	baseLogger := New(
		WithOutput(&buf),
		WithLevel(DebugLevel),
	)
	runtimeLogger := NewRuntimeLogger(baseLogger)

	tests := []struct {
		name     string
		logFunc  func()
		expected string
	}{
		{
			name:     "task created",
			logFunc:  func() { runtimeLogger.LogTaskCreated("task-1", "plugin-1") },
			expected: "task created",
		},
		{
			name:     "task started",
			logFunc:  func() { runtimeLogger.LogTaskStarted("task-1", "running") },
			expected: "task started",
		},
		{
			name:     "task completed",
			logFunc:  func() { runtimeLogger.LogTaskCompleted("task-1", "done") },
			expected: "task completed",
		},
		{
			name:     "state transition",
			logFunc:  func() { runtimeLogger.LogStateTransition("task-1", "pending", "running") },
			expected: "state transition",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf.Reset()
			tt.logFunc()
			output := buf.String()
			if !strings.Contains(output, tt.expected) {
				t.Errorf("expected output to contain %q, got %q", tt.expected, output)
			}
		})
	}
}

func TestFieldHelpers(t *testing.T) {
	tests := []struct {
		name     string
		field    Field
		expected string
	}{
		{
			name:     "string field",
			field:    String("key", "value"),
			expected: "value",
		},
		{
			name:     "int field",
			field:    Int("key", 42),
			expected: "42",
		},
		{
			name:     "duration field",
			field:    Duration("key", time.Second),
			expected: "1s",
		},
		{
			name:     "task id field",
			field:    TaskID("task-123"),
			expected: "task-123",
		},
		{
			name:     "plugin id field",
			field:    PluginID("plugin-456"),
			expected: "plugin-456",
		},
		{
			name:     "trace id field",
			field:    TraceID("trace-789"),
			expected: "trace-789",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.field.Value != tt.expected {
				t.Errorf("expected value %q, got %q", tt.expected, tt.field.Value)
			}
		})
	}
}

func TestErrorField(t *testing.T) {
	// 测试 nil 错误
	field := Error(nil)
	if field.Value != "" {
		t.Errorf("expected empty value for nil error, got %q", field.Value)
	}

	// 测试非 nil 错误
	testErr := fmt.Errorf("test error")
	field = Error(testErr)
	if field.Value != "test error" {
		t.Errorf("expected error message, got %q", field.Value)
	}
}