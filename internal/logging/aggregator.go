package logging

import (
	"context"
	"sync"
	"time"
)

// Aggregator 提供日志聚合功能
type Aggregator interface {
	// Start 启动聚合器
	Start(ctx context.Context) error
	// Stop 停止聚合器
	Stop() error
	// Submit 提交日志条目进行聚合
	Submit(entry Entry) error
	// Query 查询聚合后的日志
	Query(ctx context.Context, filter Filter) ([]AggregatedEntry, error)
}

// Filter 定义日志查询过滤条件
type Filter struct {
	StartTime  time.Time
	EndTime    time.Time
	Level      Level
	TaskID     string
	PluginID   string
	TraceID    string
	SearchText string
	Limit      int
}

// AggregatedEntry 表示聚合后的日志条目
type AggregatedEntry struct {
	Entry
	Count      int           `json:"count"`
	FirstSeen  time.Time     `json:"first_seen"`
	LastSeen   time.Time     `json:"last_seen"`
	TimeWindow time.Duration `json:"time_window"`
}

// MemoryAggregator 是内存中的日志聚合器实现
type MemoryAggregator struct {
	entries    []Entry
	windowSize time.Duration
	maxEntries int
	mu         sync.RWMutex
	stopCh     chan struct{}
	stopped    bool
}

// AggregatorOption 是聚合器配置选项
type AggregatorOption func(*MemoryAggregator)

// WithWindowSize 设置聚合时间窗口
func WithWindowSize(d time.Duration) AggregatorOption {
	return func(a *MemoryAggregator) {
		a.windowSize = d
	}
}

// WithMaxEntries 设置最大条目数
func WithMaxEntries(n int) AggregatorOption {
	return func(a *MemoryAggregator) {
		a.maxEntries = n
	}
}

// NewMemoryAggregator 创建新的内存聚合器
func NewMemoryAggregator(opts ...AggregatorOption) *MemoryAggregator {
	a := &MemoryAggregator{
		entries:    make([]Entry, 0, 1000),
		windowSize: time.Minute,
		maxEntries: 10000,
		stopCh:     make(chan struct{}),
	}

	for _, opt := range opts {
		opt(a)
	}

	return a
}

// Start 启动聚合器
func (a *MemoryAggregator) Start(ctx context.Context) error {
	go a.cleanupLoop(ctx)
	return nil
}

// Stop 停止聚合器
func (a *MemoryAggregator) Stop() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.stopped {
		a.stopped = true
		close(a.stopCh)
	}
	return nil
}

// Submit 提交日志条目
func (a *MemoryAggregator) Submit(entry Entry) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.stopped {
		return nil
	}

	// 如果超过最大条目数，移除最旧的
	if len(a.entries) >= a.maxEntries {
		a.entries = a.entries[1:]
	}

	a.entries = append(a.entries, entry)
	return nil
}

// Query 查询日志
func (a *MemoryAggregator) Query(ctx context.Context, filter Filter) ([]AggregatedEntry, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	var result []AggregatedEntry
	windowMap := make(map[string]*AggregatedEntry)

	for _, entry := range a.entries {
		// 应用过滤条件
		if !a.matchesFilter(entry, filter) {
			continue
		}

		// 计算时间窗口键
		windowKey := a.calculateWindowKey(entry, filter)

		if agg, exists := windowMap[windowKey]; exists {
			agg.Count++
			if entry.Timestamp.Before(agg.FirstSeen) {
				agg.FirstSeen = entry.Timestamp
			}
			if entry.Timestamp.After(agg.LastSeen) {
				agg.LastSeen = entry.Timestamp
				agg.Entry = entry // 使用最新的条目作为代表
			}
		} else {
			windowMap[windowKey] = &AggregatedEntry{
				Entry:      entry,
				Count:      1,
				FirstSeen:  entry.Timestamp,
				LastSeen:   entry.Timestamp,
				TimeWindow: a.windowSize,
			}
		}

		if filter.Limit > 0 && len(windowMap) >= filter.Limit {
			break
		}
	}

	// 转换 map 为 slice
	for _, agg := range windowMap {
		result = append(result, *agg)
	}

	return result, nil
}

func (a *MemoryAggregator) matchesFilter(entry Entry, filter Filter) bool {
	if !filter.StartTime.IsZero() && entry.Timestamp.Before(filter.StartTime) {
		return false
	}
	if !filter.EndTime.IsZero() && entry.Timestamp.After(filter.EndTime) {
		return false
	}
	if filter.Level != "" && entry.Level != filter.Level {
		if levelPriority[entry.Level] < levelPriority[filter.Level] {
			return false
		}
	}
	if filter.TaskID != "" && entry.TaskID != filter.TaskID {
		return false
	}
	if filter.PluginID != "" && entry.PluginID != filter.PluginID {
		return false
	}
	if filter.TraceID != "" && entry.TraceID != filter.TraceID {
		return false
	}
	if filter.SearchText != "" && entry.Message != filter.SearchText {
		return false
	}
	return true
}

func (a *MemoryAggregator) calculateWindowKey(entry Entry, filter Filter) string {
	// 简化实现：按时间窗口分组
	windowStart := entry.Timestamp.Truncate(a.windowSize)
	return windowStart.Format(time.RFC3339) + "/" + string(entry.Level)
}

func (a *MemoryAggregator) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(a.windowSize)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-a.stopCh:
			return
		case <-ticker.C:
			a.cleanup()
		}
	}
}

func (a *MemoryAggregator) cleanup() {
	a.mu.Lock()
	defer a.mu.Unlock()

	// 清理超过 10 个时间窗口的旧条目
	cutoff := time.Now().UTC().Add(-10 * a.windowSize)
	var newEntries []Entry
	for _, entry := range a.entries {
		if entry.Timestamp.After(cutoff) {
			newEntries = append(newEntries, entry)
		}
	}
	a.entries = newEntries
}

// Stats 返回聚合器统计信息
type Stats struct {
	TotalEntries   int
	OldestEntry    time.Time
	NewestEntry    time.Time
	WindowSize     time.Duration
	MemoryEstimate int64
}

// GetStats 获取聚合器统计信息
func (a *MemoryAggregator) GetStats() Stats {
	a.mu.RLock()
	defer a.mu.RUnlock()

	stats := Stats{
		TotalEntries: len(a.entries),
		WindowSize:   a.windowSize,
	}

	if len(a.entries) > 0 {
		stats.OldestEntry = a.entries[0].Timestamp
		stats.NewestEntry = a.entries[len(a.entries)-1].Timestamp
	}

	// 粗略估计内存使用
	stats.MemoryEstimate = int64(len(a.entries) * 256)

	return stats
}

// LogAggregator 是全局日志聚合器实例
var LogAggregator Aggregator = NewMemoryAggregator()

// InitAggregator 初始化全局聚合器
func InitAggregator(ctx context.Context, opts ...AggregatorOption) error {
	LogAggregator = NewMemoryAggregator(opts...)
	return LogAggregator.Start(ctx)
}

// ShutdownAggregator 关闭全局聚合器
func ShutdownAggregator() error {
	if LogAggregator != nil {
		return LogAggregator.Stop()
	}
	return nil
}
