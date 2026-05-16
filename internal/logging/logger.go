// Package logging 提供 Odyssey 的结构化日志和日志聚合功能
package logging

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Level 表示日志级别
type Level string

const (
	// DebugLevel 调试级别
	DebugLevel Level = "debug"
	// InfoLevel 信息级别
	InfoLevel Level = "info"
	// WarnLevel 警告级别
	WarnLevel Level = "warn"
	// ErrorLevel 错误级别
	ErrorLevel Level = "error"
	// FatalLevel 致命级别
	FatalLevel Level = "fatal"
)

// levelPriority 定义日志级别优先级
var levelPriority = map[Level]int{
	DebugLevel: 0,
	InfoLevel:  1,
	WarnLevel:  2,
	ErrorLevel: 3,
	FatalLevel: 4,
}

// Entry 表示一条日志记录
type Entry struct {
	Timestamp time.Time         `json:"timestamp"`
	Level     Level             `json:"level"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	TaskID    string            `json:"task_id,omitempty"`
	PluginID  string            `json:"plugin_id,omitempty"`
	TraceID   string            `json:"trace_id,omitempty"`
}

// Logger 是 Odyssey 的结构化日志接口
type Logger interface {
	// Debug 记录调试日志
	Debug(msg string, fields ...Field)
	// Info 记录信息日志
	Info(msg string, fields ...Field)
	// Warn 记录警告日志
	Warn(msg string, fields ...Field)
	// Error 记录错误日志
	Error(msg string, fields ...Field)
	// Fatal 记录致命日志并退出
	Fatal(msg string, fields ...Field)

	// With 创建带有附加字段的 Logger
	With(fields ...Field) Logger
	// WithContext 从 context 中提取追踪信息创建 Logger
	WithContext(ctx context.Context) Logger

	// SetLevel 设置日志级别
	SetLevel(level Level)
	// GetLevel 获取当前日志级别
	GetLevel() Level
}

type coreLogger interface {
	Logger
	log(level Level, msg string, fields []Field)
}

// Field 表示日志字段
type Field struct {
	Key   string
	Value string
}

// String 创建字符串字段
func String(key, value string) Field {
	return Field{Key: key, Value: value}
}

// Int 创建整数字段
func Int(key string, value int) Field {
	return Field{Key: key, Value: fmt.Sprintf("%d", value)}
}

// Duration 创建持续时间字段
func Duration(key string, value time.Duration) Field {
	return Field{Key: key, Value: value.String()}
}

// Err 创建错误字段
func Err(err error) Field {
	if err == nil {
		return Field{Key: "error", Value: ""}
	}
	return Field{Key: "error", Value: err.Error()}
}

// TaskID 创建任务 ID 字段
func TaskID(id string) Field {
	return Field{Key: "task_id", Value: id}
}

// PluginID 创建插件 ID 字段
func PluginID(id string) Field {
	return Field{Key: "plugin_id", Value: id}
}

// TraceID 创建追踪 ID 字段
func TraceID(id string) Field {
	return Field{Key: "trace_id", Value: id}
}

// stdLogger 是标准 Logger 实现
type stdLogger struct {
	level     Level
	output    io.Writer
	formatter Formatter
	fields    map[string]string
	mu        sync.RWMutex
}

// Formatter 定义日志格式化接口
type Formatter interface {
	Format(entry Entry) ([]byte, error)
}

// JSONFormatter JSON 格式格式化器
type JSONFormatter struct{}

// Format 将日志条目格式化为 JSON
func (f *JSONFormatter) Format(entry Entry) ([]byte, error) {
	return json.Marshal(entry)
}

// TextFormatter 文本格式格式化器
type TextFormatter struct {
	DisableColors bool
}

// Format 将日志条目格式化为文本
func (f *TextFormatter) Format(entry Entry) ([]byte, error) {
	var buf []byte
	buf = append(buf, entry.Timestamp.Format(time.RFC3339)...)
	buf = append(buf, " ["...)
	buf = append(buf, string(entry.Level)...)
	buf = append(buf, "] "...)
	buf = append(buf, entry.Message...)

	for key, value := range entry.Fields {
		buf = append(buf, " "...)
		buf = append(buf, key...)
		buf = append(buf, "="...)
		buf = append(buf, value...)
	}

	if entry.TaskID != "" {
		buf = append(buf, " task_id="...)
		buf = append(buf, entry.TaskID...)
	}
	if entry.PluginID != "" {
		buf = append(buf, " plugin_id="...)
		buf = append(buf, entry.PluginID...)
	}
	if entry.TraceID != "" {
		buf = append(buf, " trace_id="...)
		buf = append(buf, entry.TraceID...)
	}

	buf = append(buf, "\n"...)
	return buf, nil
}

// New 创建新的 Logger
func New(opts ...Option) Logger {
	l := &stdLogger{
		level:     InfoLevel,
		output:    os.Stdout,
		formatter: &TextFormatter{},
		fields:    make(map[string]string),
	}

	for _, opt := range opts {
		opt(l)
	}

	return l
}

// Option 是 Logger 配置选项
type Option func(*stdLogger)

// WithLevel 设置日志级别
func WithLevel(level Level) Option {
	return func(l *stdLogger) {
		l.level = level
	}
}

// WithOutput 设置输出目标
func WithOutput(w io.Writer) Option {
	return func(l *stdLogger) {
		l.output = w
	}
}

// WithFormatter 设置格式化器
func WithFormatter(f Formatter) Option {
	return func(l *stdLogger) {
		l.formatter = f
	}
}

// WithJSONFormatter 使用 JSON 格式化器
func WithJSONFormatter() Option {
	return func(l *stdLogger) {
		l.formatter = &JSONFormatter{}
	}
}

// WithFields 设置默认字段
func WithFields(fields map[string]string) Option {
	return func(l *stdLogger) {
		for k, v := range fields {
			l.fields[k] = v
		}
	}
}

func (l *stdLogger) log(level Level, msg string, fields []Field) {
	if levelPriority[level] < levelPriority[l.level] {
		return
	}

	entry := Entry{
		Timestamp: time.Now().UTC(),
		Level:     level,
		Message:   msg,
		Fields:    make(map[string]string),
	}

	// 复制默认字段
	l.mu.RLock()
	for k, v := range l.fields {
		entry.Fields[k] = v
	}
	l.mu.RUnlock()

	// 处理传入的字段
	for _, f := range fields {
		switch f.Key {
		case "task_id":
			entry.TaskID = f.Value
		case "plugin_id":
			entry.PluginID = f.Value
		case "trace_id":
			entry.TraceID = f.Value
		default:
			entry.Fields[f.Key] = f.Value
		}
	}

	data, err := l.formatter.Format(entry)
	if err != nil {
		// 格式化失败时，使用简单输出
		fmt.Fprintf(l.output, "[LOG ERROR] %v\n", err)
		return
	}

	l.mu.Lock()
	l.output.Write(data)
	l.mu.Unlock()

	if level == FatalLevel {
		os.Exit(1)
	}
}

func (l *stdLogger) Debug(msg string, fields ...Field) {
	l.log(DebugLevel, msg, fields)
}

func (l *stdLogger) Info(msg string, fields ...Field) {
	l.log(InfoLevel, msg, fields)
}

func (l *stdLogger) Warn(msg string, fields ...Field) {
	l.log(WarnLevel, msg, fields)
}

func (l *stdLogger) Error(msg string, fields ...Field) {
	l.log(ErrorLevel, msg, fields)
}

func (l *stdLogger) Fatal(msg string, fields ...Field) {
	l.log(FatalLevel, msg, fields)
}

func (l *stdLogger) With(fields ...Field) Logger {
	newFields := make(map[string]string)
	l.mu.RLock()
	for k, v := range l.fields {
		newFields[k] = v
	}
	l.mu.RUnlock()

	var taskID, pluginID, traceID string
	for _, f := range fields {
		switch f.Key {
		case "task_id":
			taskID = f.Value
		case "plugin_id":
			pluginID = f.Value
		case "trace_id":
			traceID = f.Value
		default:
			newFields[f.Key] = f.Value
		}
	}

	if taskID != "" {
		newFields["task_id"] = taskID
	}
	if pluginID != "" {
		newFields["plugin_id"] = pluginID
	}
	if traceID != "" {
		newFields["trace_id"] = traceID
	}

	return &stdLogger{
		level:     l.level,
		output:    l.output,
		formatter: l.formatter,
		fields:    newFields,
	}
}

func (l *stdLogger) WithContext(ctx context.Context) Logger {
	// 从 context 中提取追踪信息
	// 简化实现，实际可以集成 OpenTelemetry 等
	return l
}

func (l *stdLogger) SetLevel(level Level) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = level
}

func (l *stdLogger) GetLevel() Level {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.level
}

// Default 是默认 Logger 实例
var Default Logger = New()
var defaultCore = Default.(coreLogger)

// 包级别的便捷函数

func Debug(msg string, fields ...Field) {
	defaultCore.Debug(msg, fields...)
}

func Info(msg string, fields ...Field) {
	defaultCore.Info(msg, fields...)
}

func Warn(msg string, fields ...Field) {
	defaultCore.Warn(msg, fields...)
}

func Error(msg string, fields ...Field) {
	defaultCore.Error(msg, fields...)
}

func Fatal(msg string, fields ...Field) {
	defaultCore.Fatal(msg, fields...)
}
