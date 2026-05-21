package runtime

import (
	"sync"
	"time"

	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/health"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/knowledge"
	"github.com/odyssey-ai/odyssey/internal/metrics"
	"github.com/odyssey-ai/odyssey/internal/quality"
	"github.com/odyssey-ai/odyssey/internal/review"
	"github.com/odyssey-ai/odyssey/internal/watcher"
)

// IntegratedRuntime extends Runtime with all L1 features
type IntegratedRuntime struct {
	*Runtime

	// New L1 modules
	knowledge *knowledge.Manager
	guards    *fsm.GuardRegistry
	hooks     *fsm.HookRegistry
	quality   *quality.MemoryQualityRuntime
	metrics   *metrics.MemoryRegistry
	health    *health.MemoryHealthService
	auditor   *audit.Auditor

	// Side effect tracking
	sideEffects *idempotency.SideEffectManager

	// Artifact tracking
	artifactStore artifact.Store

	// Review tracking
	reviewStore review.Store

	// Watcher engine
	watcherStore  watcher.Store
	watcherEngine *watcher.Engine
	watcherEventCh chan watcherEvent
	watcherDoneCh  chan struct{}

	// Configuration
	config *Config

	mu sync.RWMutex
}

// Config holds L1 feature configuration
type Config struct {
	EnableKnowledge   bool
	EnableGuard       bool
	EnableHook        bool
	EnableQualityGate bool
	EnableMetrics     bool
	EnableAudit       bool
	EnableHealthCheck bool
	EnableSideEffects bool
	EnableArtifacts   bool
	EnableReviews     bool
	EnableWatcher     bool

	// Knowledge config
	KnowledgeSchema *knowledge.Schema

	// Quality gate names
	PreTransitionGate  string
	PostTransitionGate string

	// Quality gate thresholds (0 = use built-in defaults)
	PreGateMinScore    float64
	PreGateMinPassRate float64
	PostGateMinScore    float64
	PostGateMinPassRate float64

	// Quality gate failure action defaults (override per-gate FailureAction values)
	MaxRetries int
	RetryDelay time.Duration

	// Metrics flush interval
	MetricsFlushInterval time.Duration

	// Audit queue size
	AuditQueueSize int
}

// DefaultConfig returns a config with all features enabled
func DefaultConfig() *Config {
	return &Config{
		EnableKnowledge:   true,
		EnableGuard:       true,
		EnableHook:        true,
		EnableQualityGate: true,
		EnableMetrics:     true,
		EnableAudit:       true,
		EnableHealthCheck: true,
		EnableSideEffects: true,
		EnableArtifacts:   true,
		EnableReviews:     true,
		EnableWatcher:     true,

		PreTransitionGate:  "pre_transition",
		PostTransitionGate: "post_transition",

		MaxRetries: 3,
		RetryDelay: 5 * time.Second,

		MetricsFlushInterval: 30 * time.Second,
		AuditQueueSize:       100,
	}
}

// NewIntegratedRuntime creates a new integrated runtime with all L1 features
func NewIntegratedRuntime(store Store, config *Config) (*IntegratedRuntime, error) {
	if config == nil {
		config = DefaultConfig()
	}

	rt := &IntegratedRuntime{
		Runtime: New(store),
		config:  config,
	}

	// Initialize modules
	rt.initKnowledge()
	rt.initGuards()
	rt.initHooks()
	rt.initQualityGates()
	rt.initMetrics()
	rt.initHealth()
	rt.initAudit()
	rt.initSideEffects()
	rt.initArtifacts()
	rt.initReviews()
	rt.initWatchers()

	// Register health checks
	rt.registerHealthChecks(store)

	return rt, nil
}
