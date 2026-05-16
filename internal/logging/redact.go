package logging

import (
	"context"
	"encoding/json"
	"log/slog"
	"regexp"
	"strings"
	"sync"
)

// RedactMode 定义脱敏模式
type RedactMode int

const (
	// RedactModeMask 掩码模式：保留部分字符，其余用掩码替换
	RedactModeMask RedactMode = iota
	// RedactModeRemove 移除模式：完全移除敏感字段
	RedactModeRemove
	// RedactModeReplace 替换模式：用固定字符串替换敏感值
	RedactModeReplace
)

// RedactionPolicy 定义脱敏策略
type RedactionPolicy struct {
	// Enabled 是否启用脱敏
	Enabled bool
	// Mode 脱敏模式
	Mode RedactMode
	// ReplaceWith 替换模式下使用的占位字符串，默认 "[REDACTED]"
	ReplaceWith string
	// CustomPatterns 自定义脱敏模式
	CustomPatterns []RedactionPattern
}

// RedactionPattern 定义脱敏匹配模式
type RedactionPattern struct {
	// Name 模式名称，如 "api_key", "password", "token"
	Name string
	// MatchFunc 匹配函数，返回 true 表示需要脱敏
	MatchFunc func(key string) bool
	// Priority 优先级，数值越高优先级越高
	Priority int
}

// Redactor 定义脱敏器接口
type Redactor interface {
	// Redact 对 map 数据进行脱敏处理，返回新的 map
	Redact(data map[string]interface{}) map[string]interface{}
	// RedactString 对字符串值进行脱敏处理
	RedactString(s string) string
	// AddPattern 添加自定义脱敏模式
	AddPattern(pattern RedactionPattern)
	// SetPolicy 设置脱敏策略
	SetPolicy(policy RedactionPolicy)
}

// SecretRedactor 是 Redactor 接口的线程安全实现
type SecretRedactor struct {
	mu       sync.RWMutex
	policy   RedactionPolicy
	patterns []RedactionPattern
}

// DefaultRedactionPolicy 返回默认脱敏策略
func DefaultRedactionPolicy() RedactionPolicy {
	return RedactionPolicy{
		Enabled:     true,
		Mode:        RedactModeReplace,
		ReplaceWith: "[REDACTED]",
	}
}

// NewSecretRedactor 创建带默认模式的 SecretRedactor
func NewSecretRedactor() *SecretRedactor {
	r := &SecretRedactor{
		policy: DefaultRedactionPolicy(),
	}

	r.patterns = []RedactionPattern{
		{
			Name: "api_key",
			MatchFunc: func(key string) bool {
				lower := strings.ToLower(key)
				return strings.HasPrefix(lower, "odk_") ||
					strings.Contains(lower, "api_key") ||
					strings.Contains(lower, "apikey") ||
					strings.Contains(lower, "api-key")
			},
			Priority: 100,
		},
		{
			Name: "password",
			MatchFunc: func(key string) bool {
				lower := strings.ToLower(key)
				return lower == "password" ||
					lower == "passwd" ||
					lower == "pwd" ||
					strings.Contains(lower, "password") ||
					strings.Contains(lower, "passwd")
			},
			Priority: 90,
		},
		{
			Name: "token",
			MatchFunc: func(key string) bool {
				lower := strings.ToLower(key)
				return lower == "token" ||
					lower == "access_token" ||
					lower == "refresh_token" ||
					strings.Contains(lower, "token") ||
					strings.Contains(lower, "bearer")
			},
			Priority: 80,
		},
		{
			Name: "secret",
			MatchFunc: func(key string) bool {
				lower := strings.ToLower(key)
				return lower == "secret" ||
					lower == "api_secret" ||
					lower == "client_secret" ||
					strings.Contains(lower, "secret")
			},
			Priority: 85,
		},
		{
			Name: "connection_string",
			MatchFunc: func(key string) bool {
				lower := strings.ToLower(key)
				return lower == "connection_string" ||
					lower == "conn_str" ||
					lower == "database_url" ||
					lower == "db_url" ||
					lower == "redis_url" ||
					lower == "dsn"
			},
			Priority: 70,
		},
	}

	return r
}

// SetPolicy 设置脱敏策略
func (r *SecretRedactor) SetPolicy(policy RedactionPolicy) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if policy.ReplaceWith == "" {
		policy.ReplaceWith = "[REDACTED]"
	}

	r.policy = policy

	// 合并自定义模式
	if len(policy.CustomPatterns) > 0 {
		r.patterns = append(r.patterns, policy.CustomPatterns...)
	}
}

// AddPattern 添加自定义脱敏模式
func (r *SecretRedactor) AddPattern(pattern RedactionPattern) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.patterns = append(r.patterns, pattern)
}

// shouldRedact 检查给定的键是否需要脱敏
func (r *SecretRedactor) shouldRedact(key string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, p := range r.patterns {
		if p.MatchFunc(key) {
			return true
		}
	}
	return false
}

// isEnabled 检查脱敏是否启用
func (r *SecretRedactor) isEnabled() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.policy.Enabled
}

// getMode 获取当前脱敏模式
func (r *SecretRedactor) getMode() RedactMode {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.policy.Mode
}

// getReplaceWith 获取替换字符串
func (r *SecretRedactor) getReplaceWith() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.policy.ReplaceWith
}

// Redact 对 map 数据进行递归脱敏处理
func (r *SecretRedactor) Redact(data map[string]interface{}) map[string]interface{} {
	if !r.isEnabled() {
		return data
	}
	return r.redactMap(data)
}

// redactMap 递归处理 map 中的敏感字段
func (r *SecretRedactor) redactMap(data map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(data))

	for key, value := range data {
		if r.shouldRedact(key) {
			switch r.getMode() {
			case RedactModeRemove:
				// 移除模式：跳过该字段
				continue
			case RedactModeMask:
				result[key] = r.maskValue(value)
			case RedactModeReplace:
				result[key] = r.getReplaceWith()
			}
			continue
		}

		// 递归处理嵌套结构
		result[key] = r.redactValue(value)
	}

	return result
}

// redactValue 递归处理值
func (r *SecretRedactor) redactValue(value interface{}) interface{} {
	switch v := value.(type) {
	case map[string]interface{}:
		return r.redactMap(v)
	case []interface{}:
		return r.redactSlice(v)
	case string:
		return r.redactJSONString(v)
	default:
		return v
	}
}

// redactSlice 递归处理切片
func (r *SecretRedactor) redactSlice(slice []interface{}) []interface{} {
	result := make([]interface{}, len(slice))
	for i, item := range slice {
		switch v := item.(type) {
		case map[string]interface{}:
			result[i] = r.redactMap(v)
		case []interface{}:
			result[i] = r.redactSlice(v)
		case string:
			result[i] = r.redactJSONString(v)
		default:
			result[i] = v
		}
	}
	return result
}

// redactJSONString 尝试解析 JSON 字符串并对其中的敏感字段进行脱敏
func (r *SecretRedactor) redactJSONString(s string) string {
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(s), &data); err != nil {
		// 不是 JSON 字符串，检查是否包含 Bearer token
		return r.redactBearerToken(s)
	}

	redacted := r.redactMap(data)
	result, err := json.Marshal(redacted)
	if err != nil {
		return s
	}
	return string(result)
}

// redactBearerToken 脱敏字符串中的 Bearer token
func (r *SecretRedactor) redactBearerToken(s string) string {
	if !r.isEnabled() {
		return s
	}

	// 匹配 Bearer token 模式
	bearerPattern := regexp.MustCompile(`(?i)(Bearer\s+)([^\s",\]}]+)`)
	masked := bearerPattern.ReplaceAllStringFunc(s, func(match string) string {
		switch r.getMode() {
		case RedactModeRemove:
			return ""
		case RedactModeMask:
			// 保留 "Bearer " 前缀，掩码 token 部分
			parts := bearerPattern.FindStringSubmatch(match)
			if len(parts) >= 3 {
				return parts[1] + maskString(parts[2])
			}
			return match
		case RedactModeReplace:
			return "[REDACTED]"
		default:
			return match
		}
	})

	// 匹配 odk_ 前缀的 API Key
	odkPattern := regexp.MustCompile(`(odk_[a-zA-Z0-9_-]+)`)
	masked = odkPattern.ReplaceAllStringFunc(masked, func(match string) string {
		switch r.getMode() {
		case RedactModeRemove:
			return ""
		case RedactModeMask:
			return maskString(match)
		case RedactModeReplace:
			return "[REDACTED]"
		default:
			return match
		}
	})

	// 匹配连接字符串中的密码
	masked = r.redactConnectionString(masked)

	return masked
}

// redactConnectionString 脱敏连接字符串中的密码部分
func (r *SecretRedactor) redactConnectionString(s string) string {
	// 匹配常见连接字符串格式中的密码
	// 例如: postgres://user:password@host:port/db
	//      mysql://user:password@host:port/db
	//      mongodb://user:password@host:port/db
	//      redis://:password@host:port
	connStrPattern := regexp.MustCompile(`://([^:]+):([^@]+)@`)

	switch r.getMode() {
	case RedactModeRemove:
		// 移除模式：将密码部分移除
		return connStrPattern.ReplaceAllString(s, "://$1@")
	case RedactModeMask:
		return connStrPattern.ReplaceAllStringFunc(s, func(match string) string {
			parts := connStrPattern.FindStringSubmatch(match)
			if len(parts) >= 3 {
				return "://" + parts[1] + ":" + maskString(parts[2]) + "@"
			}
			return match
		})
	case RedactModeReplace:
		return connStrPattern.ReplaceAllString(s, "://$1:[REDACTED]@")
	default:
		return s
	}
}

// maskValue 对值进行掩码处理
func (r *SecretRedactor) maskValue(value interface{}) interface{} {
	switch v := value.(type) {
	case string:
		return maskString(v)
	case []byte:
		return maskString(string(v))
	default:
		return r.getReplaceWith()
	}
}

// maskString 对字符串进行掩码处理，保留前 4 个字符和后 4 个字符
func maskString(s string) string {
	runes := []rune(s)
	length := len(runes)

	if length <= 8 {
		// 太短的字符串全部掩码
		return "****"
	}

	visible := 4
	masked := make([]rune, length)
	for i := 0; i < length; i++ {
		if i < visible || i >= length-visible {
			masked[i] = runes[i]
		} else {
			masked[i] = '*'
		}
	}
	return string(masked)
}

// RedactString 对字符串值进行脱敏处理
func (r *SecretRedactor) RedactString(s string) string {
	if !r.isEnabled() {
		return s
	}
	return r.redactBearerToken(s)
}

// RedactingHandler 是 slog.Handler 的脱敏包装器
type RedactingHandler struct {
	next     slog.Handler
	redactor *SecretRedactor
	attrs    []slog.Attr
	groups   []string
}

// NewRedactingHandler 创建新的脱敏 slog.Handler
func NewRedactingHandler(next slog.Handler, redactor *SecretRedactor) slog.Handler {
	return &RedactingHandler{
		next:     next,
		redactor: redactor,
	}
}

// Enabled 检查底层 handler 是否启用
func (h *RedactingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

// Handle 处理日志记录，自动脱敏敏感字段
func (h *RedactingHandler) Handle(ctx context.Context, r slog.Record) error {
	if !h.redactor.isEnabled() {
		return h.next.Handle(ctx, r)
	}

	// 收集所有属性并脱敏
	attrs := make([]slog.Attr, 0, len(h.attrs)+r.NumAttrs())

	// 添加固定属性（脱敏后）
	for _, attr := range h.attrs {
		attrs = append(attrs, h.redactAttr(attr))
	}

	// 添加记录属性（脱敏后）
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, h.redactAttr(a))
		return true
	})

	// 构建新的日志记录
	// 注意：slog.Record 是不可变的，需要通过底层 handler 的 WithAttrs 传递脱敏后的属性
	return h.next.Handle(ctx, r.Clone())
}

// WithAttrs 添加属性并自动脱敏
func (h *RedactingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	redactedAttrs := make([]slog.Attr, len(attrs))
	for i, attr := range attrs {
		redactedAttrs[i] = h.redactAttr(attr)
	}

	newAttrs := make([]slog.Attr, len(h.attrs)+len(redactedAttrs))
	copy(newAttrs, h.attrs)
	copy(newAttrs[len(h.attrs):], redactedAttrs)

	return &RedactingHandler{
		next:     h.next.WithAttrs(redactedAttrs),
		redactor: h.redactor,
		attrs:    newAttrs,
		groups:   h.groups,
	}
}

// WithGroup 添加日志分组
func (h *RedactingHandler) WithGroup(name string) slog.Handler {
	newGroups := make([]string, len(h.groups)+1)
	copy(newGroups, h.groups)
	newGroups[len(h.groups)] = name

	return &RedactingHandler{
		next:     h.next.WithGroup(name),
		redactor: h.redactor,
		attrs:    h.attrs,
		groups:   newGroups,
	}
}

// redactAttr 对单个 slog.Attr 进行脱敏处理
func (h *RedactingHandler) redactAttr(attr slog.Attr) slog.Attr {
	if !h.redactor.shouldRedact(attr.Key) {
		// 即使键名不匹配，也检查值中是否包含敏感信息
		if attr.Value.Kind() == slog.KindString {
			redacted := h.redactor.RedactString(attr.Value.String())
			if redacted != attr.Value.String() {
				return slog.String(attr.Key, redacted)
			}
		}
		return attr
	}

	// 键名匹配敏感模式，根据模式处理
	switch h.redactor.getMode() {
	case RedactModeRemove:
		// 移除模式：返回空属性
		return slog.Attr{}
	case RedactModeMask:
		switch attr.Value.Kind() {
		case slog.KindString:
			return slog.String(attr.Key, maskString(attr.Value.String()))
		default:
			return slog.String(attr.Key, "****")
		}
	case RedactModeReplace:
		return slog.String(attr.Key, h.redactor.getReplaceWith())
	default:
		return attr
	}
}
