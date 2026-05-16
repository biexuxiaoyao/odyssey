package runtime

import (
	"context"

	"github.com/odyssey-ai/odyssey/internal/fsm"
)

// === Guard Conditions ===

func (r *IntegratedRuntime) initGuards() {
	r.guards = fsm.NewGuardRegistry()

	// Register built-in guards
	r.guards.Register(fsm.GuardCondition{
		Name:        "always-allow",
		Description: "Always allows the transition",
		Evaluate:    fsm.AlwaysAllow,
	})

	r.guards.Register(fsm.GuardCondition{
		Name:        "context-exists",
		Description: "Checks if a context key exists",
		Evaluate: func(ctx context.Context, input fsm.GuardInput) (bool, error) {
			return fsm.ContextKeyExists("allow_transition")(ctx, input)
		},
	})
}

// RegisterGuard registers a custom guard condition
func (r *IntegratedRuntime) RegisterGuard(guard fsm.GuardCondition) error {
	return r.guards.Register(guard)
}

// EvaluateGuards evaluates guard conditions for a transition
func (r *IntegratedRuntime) EvaluateGuards(ctx context.Context, transition fsm.Transition, taskCtx map[string]interface{}) (bool, fsm.GuardResult) {
	if !r.config.EnableGuard || len(transition.GuardNames) == 0 {
		return true, fsm.GuardResult{Allowed: true}
	}

	input := fsm.GuardInput{
		TaskContext: taskCtx,
	}

	result := r.guards.Evaluate(ctx, transition.GuardNames, input)
	return result.Allowed, result
}

// === Hook Execution ===

func (r *IntegratedRuntime) initHooks() {
	r.hooks = fsm.NewHookRegistry()
}

// RegisterEnterHook registers an enter hook for a state
func (r *IntegratedRuntime) RegisterEnterHook(state string, hook fsm.Hook) error {
	return r.hooks.RegisterEnterHook(state, hook)
}

// RegisterExitHook registers an exit hook for a state
func (r *IntegratedRuntime) RegisterExitHook(state string, hook fsm.Hook) error {
	return r.hooks.RegisterExitHook(state, hook)
}

// RegisterTransitionHook registers a transition hook
func (r *IntegratedRuntime) RegisterTransitionHook(fromState, toState string, hook fsm.Hook) error {
	return r.hooks.RegisterTransitionHook(fromState, toState, hook)
}

// ExecuteTransitionHooks executes the full hook chain for a transition
func (r *IntegratedRuntime) ExecuteTransitionHooks(ctx context.Context, fromState, toState string, input fsm.HookInput) fsm.HookResult {
	if !r.config.EnableHook {
		return fsm.HookResult{Success: true}
	}

	return r.hooks.ExecuteFullTransition(ctx, fromState, toState, input)
}
