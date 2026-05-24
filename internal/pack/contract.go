package pack

import (
	"context"

	"github.com/odyssey-ai/odyssey/internal/plugins"
)

// Pack defines the lifecycle contract between a distributable unit of
// functionality and the Odyssey core runtime.
//
// A Pack extends the Plugin concept with lifecycle hooks, domain metadata,
// and dependency declarations — enabling deterministic initialization,
// validation, activation, and deactivation without changing the core FSM,
// retry, or re-drive semantics.
type Pack interface {
	// Manifest returns the pack's identity and metadata.
	Manifest() PackManifest

	// Plugin returns the underlying Plugin instance.
	// Returns nil for meta-packs that coordinate other packs.
	Plugin() plugins.Plugin

	// Init initializes the pack's internal state. Called once at
	// registration time. Must be deterministic (no network calls).
	Init(ctx context.Context) error

	// Validate checks that the pack is correctly configured.
	// Called after Init, before Activate.
	Validate(ctx context.Context) error

	// Activate transitions the pack into an active state. At this point
	// the pack can register hooks, validators, and knowledge seeds
	// with the runtime.
	Activate(ctx context.Context) error

	// Deactivate tears down the pack's active state. Called during
	// graceful shutdown.
	Deactivate(ctx context.Context) error
}

// LifecycleStage describes which stage of the pack lifecycle is active.
type LifecycleStage string

const (
	StageNone       LifecycleStage = ""
	StageInitialized LifecycleStage = "initialized"
	StageValidated   LifecycleStage = "validated"
	StageActivated   LifecycleStage = "activated"
	StageDeactivated LifecycleStage = "deactivated"
)

// LifecycleState tracks a pack's lifecycle progression.
type LifecycleState struct {
	Stage LifecycleStage
	Error error // non-nil if the last lifecycle step failed
}

// LifecycleRunner drives a Pack through its lifecycle stages in order.
type LifecycleRunner struct {
	pack  Pack
	state LifecycleState
}

// NewLifecycleRunner creates a runner for the given pack.
func NewLifecycleRunner(pack Pack) *LifecycleRunner {
	return &LifecycleRunner{
		pack:  pack,
		state: LifecycleState{Stage: StageNone},
	}
}

// State returns the current lifecycle state.
func (r *LifecycleRunner) State() LifecycleState {
	return r.state
}

// Init runs the Init hook and updates state.
func (r *LifecycleRunner) Init(ctx context.Context) error {
	if err := r.pack.Init(ctx); err != nil {
		r.state = LifecycleState{Stage: StageNone, Error: err}
		return err
	}
	r.state = LifecycleState{Stage: StageInitialized}
	return nil
}

// Validate runs the Validate hook and updates state.
func (r *LifecycleRunner) Validate(ctx context.Context) error {
	if err := r.pack.Validate(ctx); err != nil {
		r.state = LifecycleState{Stage: StageValidated, Error: err}
		return err
	}
	r.state = LifecycleState{Stage: StageValidated}
	return nil
}

// Activate runs the Activate hook and updates state.
func (r *LifecycleRunner) Activate(ctx context.Context) error {
	if err := r.pack.Activate(ctx); err != nil {
		r.state = LifecycleState{Stage: StageActivated, Error: err}
		return err
	}
	r.state = LifecycleState{Stage: StageActivated}
	return nil
}

// Deactivate runs the Deactivate hook and updates state.
func (r *LifecycleRunner) Deactivate(ctx context.Context) error {
	if err := r.pack.Deactivate(ctx); err != nil {
		r.state = LifecycleState{Stage: StageDeactivated, Error: err}
		return err
	}
	r.state = LifecycleState{Stage: StageDeactivated}
	return nil
}

// RunAll runs the full lifecycle: Init → Validate → Activate.
// Returns the first error, if any.
func (r *LifecycleRunner) RunAll(ctx context.Context) error {
	if err := r.Init(ctx); err != nil {
		return err
	}
	if err := r.Validate(ctx); err != nil {
		return err
	}
	if err := r.Activate(ctx); err != nil {
		return err
	}
	return nil
}

// Shutdown runs Deactivate. Safe to call regardless of current state.
func (r *LifecycleRunner) Shutdown(ctx context.Context) error {
	return r.Deactivate(ctx)
}
