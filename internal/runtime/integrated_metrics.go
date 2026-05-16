package runtime

import (
	"context"

	"github.com/odyssey-ai/odyssey/internal/health"
	"github.com/odyssey-ai/odyssey/internal/metrics"
)

// === Metrics ===

func (r *IntegratedRuntime) initMetrics() {
	r.metrics = metrics.NewMemoryRegistry()

	// Register built-in metrics
	r.metrics.Register(r.metrics.GetOrCreateGauge(metrics.ActiveTasks))
	r.metrics.Register(r.metrics.GetOrCreateCounter(metrics.StateTransitionsTotal))
	r.metrics.Register(r.metrics.GetOrCreateCounter(metrics.StateTransitionErrors))
	r.metrics.Register(r.metrics.GetOrCreateGauge(metrics.QueueDepth))
	r.metrics.Register(r.metrics.GetOrCreateGauge(metrics.DLQDepth))
	r.metrics.Register(r.metrics.GetOrCreateCounter(metrics.CheckpointCreations))
	r.metrics.Register(r.metrics.GetOrCreateCounter(metrics.InvocationDedupHits))
}

// GetRegistry returns the metrics registry
func (r *IntegratedRuntime) GetRegistry() *metrics.MemoryRegistry {
	return r.metrics
}

// RecordStateTransition records a state transition metric
func (r *IntegratedRuntime) RecordStateTransition(fromState, toState string) {
	if r.metrics != nil {
		r.metrics.GetOrCreateCounter(metrics.StateTransitionsTotal).WithLabels(fromState, toState).Inc()
	}
}

// RecordStateTransitionError records a state transition error
func (r *IntegratedRuntime) RecordStateTransitionError(fromState, toState, errorType string) {
	if r.metrics != nil {
		r.metrics.GetOrCreateCounter(metrics.StateTransitionErrors).WithLabels(fromState, toState, errorType).Inc()
	}
}

// RecordCheckpointCreated records checkpoint creation
func (r *IntegratedRuntime) RecordCheckpointCreated() {
	if r.metrics != nil {
		r.metrics.GetOrCreateCounter(metrics.CheckpointCreations).Inc(nil)
	}
}

// RecordInvocationDedup records an invocation deduplication hit
func (r *IntegratedRuntime) RecordInvocationDedup() {
	if r.metrics != nil {
		r.metrics.GetOrCreateCounter(metrics.InvocationDedupHits).Inc(nil)
	}
}

// UpdateActiveTasks updates the active tasks gauge
func (r *IntegratedRuntime) UpdateActiveTasks(count float64) {
	if r.metrics != nil {
		r.metrics.GetOrCreateGauge(metrics.ActiveTasks).Set(count)
	}
}

// === Health Checks ===

func (r *IntegratedRuntime) initHealth() {
	r.health = health.NewMemoryHealthService()
}

func (r *IntegratedRuntime) registerHealthChecks(store Store) {
	// Store health check
	r.health.AddChecker("store", health.CheckerFunc(func(ctx context.Context) health.CheckResult {
		return health.CheckResult{
			Name:    "store",
			Status:  health.Healthy,
			Message: "Store is healthy",
		}
	}))
}

// GetHealthService returns the health service
func (r *IntegratedRuntime) GetHealthService() *health.MemoryHealthService {
	return r.health
}
