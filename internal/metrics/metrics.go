package metrics

import (
	"fmt"
	"math"
	"sync"
	"time"
)

// MetricType represents the type of a metric.
type MetricType string

const (
	TypeCounter   MetricType = "counter"
	TypeGauge     MetricType = "gauge"
	TypeHistogram MetricType = "histogram"
)

// MetricDesc describes a metric's metadata.
type MetricDesc struct {
	Name string
	Help string
	Type MetricType
}

// MetricPoint represents a single data point for a metric.
type MetricPoint struct {
	Name      string
	Labels    map[string]string
	Value     float64
	Timestamp time.Time
}

// --- Counter ---

// Counter is a monotonically increasing metric.
type Counter interface {
	Inc()
	Add(float64)
}

// --- Gauge ---

// Gauge is a metric that can go up and down.
type Gauge interface {
	Set(float64)
	Inc()
	Dec()
}

// --- Histogram ---

// Histogram observes value distributions.
type Histogram interface {
	Observe(float64)
}

// --- Collector ---

// Collector produces MetricDesc and MetricPoint snapshots.
type Collector interface {
	Describe() []MetricDesc
	Collect() []MetricPoint
}

// --- Registry ---

// Registry manages a set of Collectors.
type Registry interface {
	Register(c Collector)
	Unregister(name string)
	Collect() []MetricPoint
}

// --- Predefined metric names ---

const (
	ActiveTasks              = "odyssey_active_tasks"
	StateTransitionsTotal    = "odyssey_state_transitions_total"
	StateTransitionErrors    = "odyssey_state_transition_errors"
	QueueDepth               = "odyssey_queue_depth"
	WorkerHeartbeatMisses    = "odyssey_worker_heartbeat_misses"
	CheckpointCreations      = "odyssey_checkpoint_creations"
	CheckpointRestores       = "odyssey_checkpoint_restores"
	DLQDepth                 = "odyssey_dlq_depth"
	InvocationDedupHits      = "odyssey_invocation_dedup_hits"
	KnowledgeWriteConflicts  = "odyssey_knowledge_write_conflicts"
)

// --- Memory implementations ---

// memoryCounter is an in-memory Counter implementation.
type memoryCounter struct {
	desc  MetricDesc
	value float64
	mu    sync.RWMutex
}

func (c *memoryCounter) Inc() {
	c.Add(1)
}

func (c *memoryCounter) Add(v float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value += v
}

func (c *memoryCounter) Describe() []MetricDesc {
	return []MetricDesc{c.desc}
}

func (c *memoryCounter) Collect() []MetricPoint {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return []MetricPoint{{
		Name:      c.desc.Name,
		Value:     c.value,
		Timestamp: time.Now(),
	}}
}

// NewCounter creates a new in-memory Counter.
func NewCounter(name, help string) Counter {
	return &memoryCounter{
		desc: MetricDesc{Name: name, Help: help, Type: TypeCounter},
	}
}

// memoryGauge is an in-memory Gauge implementation.
type memoryGauge struct {
	desc  MetricDesc
	value float64
	mu    sync.RWMutex
}

func (g *memoryGauge) Set(v float64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.value = v
}

func (g *memoryGauge) Inc() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.value++
}

func (g *memoryGauge) Dec() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.value--
}

func (g *memoryGauge) Describe() []MetricDesc {
	return []MetricDesc{g.desc}
}

func (g *memoryGauge) Collect() []MetricPoint {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return []MetricPoint{{
		Name:      g.desc.Name,
		Value:     g.value,
		Timestamp: time.Now(),
	}}
}

// NewGauge creates a new in-memory Gauge.
func NewGauge(name, help string) Gauge {
	return &memoryGauge{
		desc: MetricDesc{Name: name, Help: help, Type: TypeGauge},
	}
}

// memoryHistogram is an in-memory Histogram implementation.
type memoryHistogram struct {
	desc  MetricDesc
	count uint64
	sum   float64
	min   float64
	max   float64
	mu    sync.RWMutex
}

func (h *memoryHistogram) Observe(v float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.count++
	h.sum += v
	if v < h.min || h.count == 1 {
		h.min = v
	}
	if v > h.max || h.count == 1 {
		h.max = v
	}
}

func (h *memoryHistogram) Describe() []MetricDesc {
	return []MetricDesc{h.desc}
}

func (h *memoryHistogram) Collect() []MetricPoint {
	h.mu.RLock()
	defer h.mu.RUnlock()
	now := time.Now()
	return []MetricPoint{
		{Name: h.desc.Name + "_count", Value: float64(h.count), Timestamp: now},
		{Name: h.desc.Name + "_sum", Value: h.sum, Timestamp: now},
		{Name: h.desc.Name + "_min", Value: h.min, Timestamp: now},
		{Name: h.desc.Name + "_max", Value: h.max, Timestamp: now},
	}
}

// NewHistogram creates a new in-memory Histogram.
func NewHistogram(name, help string) Histogram {
	return &memoryHistogram{
		desc: MetricDesc{Name: name, Help: help, Type: TypeHistogram},
		min:  math.Inf(1),
		max:  math.Inf(-1),
	}
}

// labeledCounter is a counter that carries label dimensions.
type labeledCounter struct {
	desc   MetricDesc
	labels []string // label key names
	values map[string]float64 // label values serialized -> counter value
	mu     sync.RWMutex
}

func (c *labeledCounter) Inc(labels map[string]string) {
	c.Add(1, labels)
}

func (c *labeledCounter) Add(v float64, labels map[string]string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := c.labelKey(labels)
	c.values[key] += v
}

func (c *labeledCounter) labelKey(labels map[string]string) string {
	var buf []byte
	for _, k := range c.labels {
		buf = append(buf, k...)
		buf = append(buf, '=')
		buf = append(buf, labels[k]...)
		buf = append(buf, ',')
	}
	return string(buf)
}

func (c *labeledCounter) Describe() []MetricDesc {
	return []MetricDesc{c.desc}
}

func (c *labeledCounter) Collect() []MetricPoint {
	c.mu.RLock()
	defer c.mu.RUnlock()
	now := time.Now()
	points := make([]MetricPoint, 0, len(c.values))
	for key, value := range c.values {
		labels := c.parseKey(key)
		points = append(points, MetricPoint{
			Name:      c.desc.Name,
			Labels:    labels,
			Value:     value,
			Timestamp: now,
		})
	}
	return points
}

func (c *labeledCounter) parseKey(key string) map[string]string {
	labels := make(map[string]string)
	parts := splitLabels(key)
	for _, part := range parts {
		for i := 0; i < len(part); i++ {
			if part[i] == '=' {
				labels[part[:i]] = part[i+1:]
				break
			}
		}
	}
	return labels
}

func splitLabels(key string) []string {
	var parts []string
	start := 0
	for i, ch := range key {
		if ch == ',' {
			parts = append(parts, key[start:i])
			start = i + 1
		}
	}
	if start < len(key) {
		parts = append(parts, key[start:])
	}
	return parts
}

// NewLabeledCounter creates a counter with label dimensions.
func NewLabeledCounter(name, help string, labelNames ...string) *labeledCounter {
	return &labeledCounter{
		desc:   MetricDesc{Name: name, Help: help, Type: TypeCounter},
		labels: labelNames,
		values: make(map[string]float64),
	}
}

// --- MemoryRegistry ---

// MemoryRegistry is an in-memory implementation of Registry.
type MemoryRegistry struct {
	mu         sync.RWMutex
	collectors map[string]Collector
}

// NewMemoryRegistry creates a new MemoryRegistry.
func NewMemoryRegistry() *MemoryRegistry {
	return &MemoryRegistry{
		collectors: make(map[string]Collector),
	}
}

func (r *MemoryRegistry) Register(c Collector) {
	r.mu.Lock()
	defer r.mu.Unlock()
	descs := c.Describe()
	for _, d := range descs {
		r.collectors[d.Name] = c
	}
}

func (r *MemoryRegistry) Unregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.collectors, name)
}

func (r *MemoryRegistry) Collect() []MetricPoint {
	r.mu.RLock()
	defer r.mu.RUnlock()
	seen := make(map[string]struct{})
	var points []MetricPoint
	for _, c := range r.collectors {
		for _, p := range c.Collect() {
			key := p.Name + fmt.Sprintf("%v", p.Labels)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			points = append(points, p)
		}
	}
	return points
}

// GetOrCreateCounter gets or creates a labeled counter
func (r *MemoryRegistry) GetOrCreateCounter(name string) *labeledCounter {
	r.mu.Lock()
	defer r.mu.Unlock()

	if c, ok := r.collectors[name]; ok {
		if lc, ok := c.(*labeledCounter); ok {
			return lc
		}
	}

	// Extract label names from name (e.g., "odyssey_state_transitions_total" -> no labels)
	// For simplicity, create without labels
	lc := &labeledCounter{
		desc:   MetricDesc{Name: name, Help: name, Type: TypeCounter},
		labels: []string{},
		values: make(map[string]float64),
	}
	r.collectors[name] = lc
	return lc
}

// GetOrCreateGauge gets or creates a gauge
func (r *MemoryRegistry) GetOrCreateGauge(name string) *memoryGauge {
	r.mu.Lock()
	defer r.mu.Unlock()

	if g, ok := r.collectors[name]; ok {
		if lg, ok := g.(*memoryGauge); ok {
			return lg
		}
	}

	g := &memoryGauge{
		desc: MetricDesc{Name: name, Help: name, Type: TypeGauge},
	}
	r.collectors[name] = g
	return g
}

// StateTransitionsTotal is a labeled counter for state transitions
var StateTransitionsTotal *labeledCounter

// StateTransitionErrors is a labeled counter for state transition errors
var StateTransitionErrors *labeledCounter

// ActiveTasks is a gauge for active tasks
var ActiveTasks *memoryGauge

// DLQDepth is a gauge for DLQ depth
var DLQDepth *memoryGauge

// CheckpointCreations is a counter for checkpoint creations
var CheckpointCreations *memoryCounter

// InvocationDedupHits is a counter for invocation dedup hits
var InvocationDedupHits *memoryCounter

func init() {
	StateTransitionsTotal = &labeledCounter{
		desc:   MetricDesc{Name: "odyssey_state_transitions_total", Help: "Total state transitions", Type: TypeCounter},
		labels: []string{"from_state", "to_state"},
		values: make(map[string]float64),
	}
	StateTransitionErrors = &labeledCounter{
		desc:   MetricDesc{Name: "odyssey_state_transition_errors", Help: "State transition errors", Type: TypeCounter},
		labels: []string{"from_state", "to_state", "error_type"},
		values: make(map[string]float64),
	}
	ActiveTasks = &memoryGauge{
		desc: MetricDesc{Name: "odyssey_active_tasks", Help: "Number of active tasks", Type: TypeGauge},
	}
	DLQDepth = &memoryGauge{
		desc: MetricDesc{Name: "odyssey_dlq_depth", Help: "DLQ depth", Type: TypeGauge},
	}
	CheckpointCreations = &memoryCounter{
		desc: MetricDesc{Name: "odyssey_checkpoint_creations", Help: "Checkpoint creations", Type: TypeCounter},
	}
	InvocationDedupHits = &memoryCounter{
		desc: MetricDesc{Name: "odyssey_invocation_dedup_hits", Help: "Invocation dedup hits", Type: TypeCounter},
	}
}
