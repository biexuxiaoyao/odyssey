package logging

import (
	"context"
	"log/slog"
)

// SlogHandler 将 Logger 适配为 slog.Handler
type SlogHandler struct {
	logger coreLogger
	attrs  []slog.Attr
	groups []string
}

// NewSlogHandler 创建新的 slog.Handler 适配器
func NewSlogHandler(logger Logger) slog.Handler {
	if logger == nil {
		return &SlogHandler{logger: defaultCore}
	}
	core, ok := logger.(coreLogger)
	if !ok {
		core = logger.With().(coreLogger)
	}
	return &SlogHandler{logger: core}
}

func (h *SlogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	// 简化实现，总是启用
	return true
}

func (h *SlogHandler) Handle(ctx context.Context, r slog.Record) error {
	fields := make([]Field, 0, len(h.attrs)+r.NumAttrs())

	// 添加固定属性
	for _, attr := range h.attrs {
		fields = append(fields, attrToField(attr))
	}

	// 添加记录属性
	r.Attrs(func(a slog.Attr) bool {
		fields = append(fields, attrToField(a))
		return true
	})

	// 转换 slog 级别到我们的级别
	var level Level
	switch {
	case r.Level >= slog.LevelError:
		level = ErrorLevel
	case r.Level >= slog.LevelWarn:
		level = WarnLevel
	case r.Level >= slog.LevelInfo:
		level = InfoLevel
	default:
		level = DebugLevel
	}

	h.logger.log(level, r.Message, fields)
	return nil
}

func (h *SlogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	newAttrs := make([]slog.Attr, len(h.attrs)+len(attrs))
	copy(newAttrs, h.attrs)
	copy(newAttrs[len(h.attrs):], attrs)
	return &SlogHandler{
		logger: h.logger,
		attrs:  newAttrs,
		groups: h.groups,
	}
}

func (h *SlogHandler) WithGroup(name string) slog.Handler {
	newGroups := make([]string, len(h.groups)+1)
	copy(newGroups, h.groups)
	newGroups[len(h.groups)] = name
	return &SlogHandler{
		logger: h.logger,
		attrs:  h.attrs,
		groups: newGroups,
	}
}

func attrToField(attr slog.Attr) Field {
	return Field{
		Key:   attr.Key,
		Value: attr.Value.String(),
	}
}

// RuntimeLogger 是运行时使用的日志接口
type RuntimeLogger struct {
	logger Logger
}

// NewRuntimeLogger 创建运行时日志记录器
func NewRuntimeLogger(logger Logger) *RuntimeLogger {
	return &RuntimeLogger{logger: logger}
}

// LogTaskCreated 记录任务创建事件
func (r *RuntimeLogger) LogTaskCreated(taskID, pluginID string) {
	r.logger.Info("task created",
		TaskID(taskID),
		PluginID(pluginID),
	)
}

// LogTaskStarted 记录任务开始事件
func (r *RuntimeLogger) LogTaskStarted(taskID, state string) {
	r.logger.Info("task started",
		TaskID(taskID),
		String("state", state),
	)
}

// LogTaskCompleted 记录任务完成事件
func (r *RuntimeLogger) LogTaskCompleted(taskID, state string) {
	r.logger.Info("task completed",
		TaskID(taskID),
		String("state", state),
	)
}

// LogTaskFailed 记录任务失败事件
func (r *RuntimeLogger) LogTaskFailed(taskID, state string, err error) {
	r.logger.Error("task failed",
		TaskID(taskID),
		String("state", state),
		Err(err),
	)
}

// LogStateTransition 记录状态转换事件
func (r *RuntimeLogger) LogStateTransition(taskID, from, to string) {
	r.logger.Debug("state transition",
		TaskID(taskID),
		String("from", from),
		String("to", to),
	)
}

// LogCheckpointCreated 记录检查点创建事件
func (r *RuntimeLogger) LogCheckpointCreated(taskID, checkpointID, checkpointType string) {
	r.logger.Debug("checkpoint created",
		TaskID(taskID),
		String("checkpoint_id", checkpointID),
		String("checkpoint_type", checkpointType),
	)
}

// LogPluginExecution 记录插件执行事件
func (r *RuntimeLogger) LogPluginExecution(taskID, pluginID, state string, durationMs int64) {
	r.logger.Debug("plugin executed",
		TaskID(taskID),
		PluginID(pluginID),
		String("state", state),
		Int("duration_ms", int(durationMs)),
	)
}

// LogLeaseAcquired 记录租约获取事件
func (r *RuntimeLogger) LogLeaseAcquired(taskID, leaseToken string) {
	r.logger.Debug("lease acquired",
		TaskID(taskID),
		String("lease_token", leaseToken),
	)
}

// LogLeaseReleased 记录租约释放事件
func (r *RuntimeLogger) LogLeaseReleased(taskID, leaseToken string) {
	r.logger.Debug("lease released",
		TaskID(taskID),
		String("lease_token", leaseToken),
	)
}

// LogDLQItemAdded 记录 DLQ 项目添加事件
func (r *RuntimeLogger) LogDLQItemAdded(taskID, itemID, state string) {
	r.logger.Warn("dlq item added",
		TaskID(taskID),
		String("item_id", itemID),
		String("state", state),
	)
}

// LogInvocationDeduped 记录幂等调用去重事件
func (r *RuntimeLogger) LogInvocationDeduped(taskID, invocationKey string) {
	r.logger.Debug("invocation deduped",
		TaskID(taskID),
		String("invocation_key", invocationKey),
	)
}
