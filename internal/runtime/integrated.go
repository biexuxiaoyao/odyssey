package runtime

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/health"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/knowledge"
	"github.com/odyssey-ai/odyssey/internal/metrics"
	"github.com/odyssey-ai/odyssey/internal/pack"
	"github.com/odyssey-ai/odyssey/internal/plugins"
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
	watcherStore   watcher.Store
	watcherEngine  *watcher.Engine
	watcherEventCh chan watcherEvent
	watcherDoneCh  chan struct{}

	// Pack lifecycle
	packRegistry *pack.Registry
	activePacks  map[string]*pack.LifecycleRunner
	failedPacks  map[string]error

	// Recovery management
	recoveryManager *RecoveryManager
	recoveryPlanner *RecoveryPlanner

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
	PreGateMinScore     float64
	PreGateMinPassRate  float64
	PostGateMinScore    float64
	PostGateMinPassRate float64

	// Quality gate failure action defaults (override per-gate FailureAction values)
	MaxRetries int
	RetryDelay time.Duration

	// LeaseTTL is the time-to-live for task leases.
	// Each chapter generation can take 2-5 minutes (LLM API call), plus retries.
	// Set to >= 900s (15min) for real LLM backends. 0 = use default (30s).
	LeaseTTL time.Duration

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
		Runtime:      New(store),
		config:       config,
		packRegistry: pack.DefaultRegistry(),
		activePacks:  make(map[string]*pack.LifecycleRunner),
		failedPacks:  make(map[string]error),
	}
	if config.LeaseTTL > 0 {
		rt.Runtime.SetLeaseTTL(config.LeaseTTL)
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

	// Initialize recovery manager so crash recovery is ready.
	rt.initRecovery()

	// Register health checks
	rt.registerHealthChecks(store)

	// Activate registered packs after runtime modules are initialized and
	// before the runtime is returned to callers for task execution.
	rt.loadPacks(context.Background())

	return rt, nil
}

// loadPacks activates all packs currently registered in the pack registry.
// Individual lifecycle failures are logged and recorded without aborting
// runtime startup, allowing other packs to continue activating.
func (r *IntegratedRuntime) loadPacks(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.packRegistry == nil {
		r.packRegistry = pack.DefaultRegistry()
	}
	if r.activePacks == nil {
		r.activePacks = make(map[string]*pack.LifecycleRunner)
	}
	if r.failedPacks == nil {
		r.failedPacks = make(map[string]error)
	}

	packs, err := pack.ResolveDependencies(r.packRegistry)
	if err != nil {
		log.Printf("pack: dependency resolution failed: %v; falling back to flat activation order", err)
		packs = r.packRegistry.List()
	}

	for _, p := range packs {
		manifest := p.Manifest()
		runner, err := pack.ActivatePack(ctx, p)
		if err != nil {
			r.failedPacks[manifest.ID] = err
			log.Printf("pack: activation failed for %q: %v", manifest.ID, err)
			continue
		}
		r.activePacks[manifest.ID] = runner
		delete(r.failedPacks, manifest.ID)
	}
}

// Pack returns a registered pack by ID, or nil if no such pack exists.
// Existing plugin lookup remains unchanged; this is the pack-discovery path.
func (r *IntegratedRuntime) Pack(id string) pack.Pack {
	registry := r.registryForLookup()
	return registry.Lookup(id)
}

// PackForPlugin returns the pack that wraps a plugin ID, or nil.
func (r *IntegratedRuntime) PackForPlugin(pluginID string) pack.Pack {
	registry := r.registryForLookup()
	return registry.LookupByPluginID(pluginID)
}

// PluginForPack returns the plugin wrapped by a pack ID, or nil.
func (r *IntegratedRuntime) PluginForPack(packID string) plugins.Plugin {
	registry := r.registryForLookup()
	return registry.PluginForPack(packID)
}

func (r *IntegratedRuntime) registryForLookup() *pack.Registry {
	r.mu.RLock()
	registry := r.packRegistry
	r.mu.RUnlock()
	if registry == nil {
		registry = pack.DefaultRegistry()
	}
	return registry
}

// PackRegistry returns the pack registry used by this runtime.
func (r *IntegratedRuntime) PackRegistry() *pack.Registry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.packRegistry
}

// Shutdown gracefully deactivates active packs and stops runtime background work.
func (r *IntegratedRuntime) Shutdown(ctx context.Context) {
	r.mu.Lock()
	runners := make(map[string]*pack.LifecycleRunner, len(r.activePacks))
	for id, runner := range r.activePacks {
		runners[id] = runner
	}
	r.mu.Unlock()

	for id, runner := range runners {
		if err := pack.DeactivatePack(ctx, runner); err != nil {
			log.Printf("pack: deactivation failed for %q: %v", id, err)
			continue
		}
		r.mu.Lock()
		delete(r.activePacks, id)
		r.mu.Unlock()
	}

	r.ShutdownWatcher()
}
