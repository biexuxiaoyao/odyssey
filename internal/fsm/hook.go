package fsm

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// HookType defines when a hook is executed
type HookType string

const (
	// HookEnter is executed when entering a state
	HookEnter HookType = "enter"
	// HookExit is executed when exiting a state
	HookExit HookType = "exit"
	// HookTransition is executed during a transition
	HookTransition HookType = "transition"
)

// Hook is a function called during state machine execution
type Hook struct {
	Name        string
	Type        HookType
	State       string // For enter/exit hooks, empty for transition hooks
	Description string
	// Execute is called to execute the hook
	Execute HookExecutor
}

// HookExecutor is a function that executes a hook
type HookExecutor func(ctx context.Context, input HookInput) (HookOutput, error)

// HookInput provides context for hook execution
type HookInput struct {
	TaskID          string
	FromState       string
	ToState         string
	Trigger         string
	TaskContext     map[string]interface{}
	PluginContext   map[string]interface{}
	KnowledgeVersion string
	TransitionAttempt int
}

// HookOutput is the result of executing a hook
type HookOutput struct {
	Success         bool
	NewTaskContext  map[string]interface{}
	NewPluginContext map[string]interface{}
	KnowledgeWrites []KnowledgeWrite
	Error           error
}

// KnowledgeWrite represents a write to the knowledge layer
type KnowledgeWrite struct {
	EntityType string
	EntityID   string
	Payload    []byte
}

// HookResult is the result of executing hooks
type HookResult struct {
	Success          bool
	ExecutedHooks    []string
	FailedHook       string
	Error            error
	FinalTaskContext map[string]interface{}
	FinalPluginContext map[string]interface{}
	KnowledgeWrites  []KnowledgeWrite
}

// HookRegistry manages hooks
type HookRegistry struct {
	hooks map[string]Hook // key: "type:state" or "type:from:to"
}

// NewHookRegistry creates a new hook registry
func NewHookRegistry() *HookRegistry {
	return &HookRegistry{
		hooks: make(map[string]Hook),
	}
}

// RegisterEnterHook registers a hook for entering a state
func (r *HookRegistry) RegisterEnterHook(state string, hook Hook) error {
	if hook.Name == "" {
		return errors.New("hook name is required")
	}
	if hook.Execute == nil {
		return fmt.Errorf("hook %q must have an executor", hook.Name)
	}
	hook.Type = HookEnter
	hook.State = state
	key := fmt.Sprintf("enter:%s", state)
	r.hooks[key] = hook
	return nil
}

// RegisterExitHook registers a hook for exiting a state
func (r *HookRegistry) RegisterExitHook(state string, hook Hook) error {
	if hook.Name == "" {
		return errors.New("hook name is required")
	}
	if hook.Execute == nil {
		return fmt.Errorf("hook %q must have an executor", hook.Name)
	}
	hook.Type = HookExit
	hook.State = state
	key := fmt.Sprintf("exit:%s", state)
	r.hooks[key] = hook
	return nil
}

// RegisterTransitionHook registers a hook for a specific transition
func (r *HookRegistry) RegisterTransitionHook(fromState, toState string, hook Hook) error {
	if hook.Name == "" {
		return errors.New("hook name is required")
	}
	if hook.Execute == nil {
		return fmt.Errorf("hook %q must have an executor", hook.Name)
	}
	hook.Type = HookTransition
	key := fmt.Sprintf("transition:%s:%s", fromState, toState)
	r.hooks[key] = hook
	return nil
}

// GetEnterHook retrieves the enter hook for a state
func (r *HookRegistry) GetEnterHook(state string) (Hook, bool) {
	key := fmt.Sprintf("enter:%s", state)
	hook, ok := r.hooks[key]
	return hook, ok
}

// GetExitHook retrieves the exit hook for a state
func (r *HookRegistry) GetExitHook(state string) (Hook, bool) {
	key := fmt.Sprintf("exit:%s", state)
	hook, ok := r.hooks[key]
	return hook, ok
}

// GetTransitionHook retrieves the transition hook for a transition
func (r *HookRegistry) GetTransitionHook(fromState, toState string) (Hook, bool) {
	key := fmt.Sprintf("transition:%s:%s", fromState, toState)
	hook, ok := r.hooks[key]
	return hook, ok
}

// ExecuteEnterHooks executes the enter hook for a state
func (r *HookRegistry) ExecuteEnterHooks(ctx context.Context, state string, input HookInput) HookResult {
	result := HookResult{
		Success:            true,
		ExecutedHooks:      []string{},
		FinalTaskContext:   input.TaskContext,
		FinalPluginContext: input.PluginContext,
		KnowledgeWrites:    []KnowledgeWrite{},
	}

	hook, ok := r.GetEnterHook(state)
	if !ok {
		return result // No hook registered, success by default
	}

	output, err := hook.Execute(ctx, input)
	if err != nil {
		result.Success = false
		result.FailedHook = hook.Name
		result.Error = fmt.Errorf("enter hook %q failed: %w", hook.Name, err)
		return result
	}

	if !output.Success {
		result.Success = false
		result.FailedHook = hook.Name
		result.Error = fmt.Errorf("enter hook %q returned failure", hook.Name)
		return result
	}

	result.ExecutedHooks = append(result.ExecutedHooks, hook.Name)
	if output.NewTaskContext != nil {
		result.FinalTaskContext = output.NewTaskContext
	}
	if output.NewPluginContext != nil {
		result.FinalPluginContext = output.NewPluginContext
	}
	result.KnowledgeWrites = append(result.KnowledgeWrites, output.KnowledgeWrites...)

	return result
}

// ExecuteExitHooks executes the exit hook for a state
func (r *HookRegistry) ExecuteExitHooks(ctx context.Context, state string, input HookInput) HookResult {
	result := HookResult{
		Success:            true,
		ExecutedHooks:      []string{},
		FinalTaskContext:   input.TaskContext,
		FinalPluginContext: input.PluginContext,
		KnowledgeWrites:    []KnowledgeWrite{},
	}

	hook, ok := r.GetExitHook(state)
	if !ok {
		return result // No hook registered, success by default
	}

	output, err := hook.Execute(ctx, input)
	if err != nil {
		result.Success = false
		result.FailedHook = hook.Name
		result.Error = fmt.Errorf("exit hook %q failed: %w", hook.Name, err)
		return result
	}

	if !output.Success {
		result.Success = false
		result.FailedHook = hook.Name
		result.Error = fmt.Errorf("exit hook %q returned failure", hook.Name)
		return result
	}

	result.ExecutedHooks = append(result.ExecutedHooks, hook.Name)
	if output.NewTaskContext != nil {
		result.FinalTaskContext = output.NewTaskContext
	}
	if output.NewPluginContext != nil {
		result.FinalPluginContext = output.NewPluginContext
	}
	result.KnowledgeWrites = append(result.KnowledgeWrites, output.KnowledgeWrites...)

	return result
}

// ExecuteTransitionHooks executes the transition hook for a transition
func (r *HookRegistry) ExecuteTransitionHooks(ctx context.Context, fromState, toState string, input HookInput) HookResult {
	result := HookResult{
		Success:            true,
		ExecutedHooks:      []string{},
		FinalTaskContext:   input.TaskContext,
		FinalPluginContext: input.PluginContext,
		KnowledgeWrites:    []KnowledgeWrite{},
	}

	hook, ok := r.GetTransitionHook(fromState, toState)
	if !ok {
		return result // No hook registered, success by default
	}

	output, err := hook.Execute(ctx, input)
	if err != nil {
		result.Success = false
		result.FailedHook = hook.Name
		result.Error = fmt.Errorf("transition hook %q failed: %w", hook.Name, err)
		return result
	}

	if !output.Success {
		result.Success = false
		result.FailedHook = hook.Name
		result.Error = fmt.Errorf("transition hook %q returned failure", hook.Name)
		return result
	}

	result.ExecutedHooks = append(result.ExecutedHooks, hook.Name)
	if output.NewTaskContext != nil {
		result.FinalTaskContext = output.NewTaskContext
	}
	if output.NewPluginContext != nil {
		result.FinalPluginContext = output.NewPluginContext
	}
	result.KnowledgeWrites = append(result.KnowledgeWrites, output.KnowledgeWrites...)

	return result
}

// ExecuteFullTransition executes all hooks for a transition: exit -> transition -> enter
func (r *HookRegistry) ExecuteFullTransition(ctx context.Context, fromState, toState string, input HookInput) HookResult {
	result := HookResult{
		Success:            true,
		ExecutedHooks:      []string{},
		FinalTaskContext:   input.TaskContext,
		FinalPluginContext: input.PluginContext,
		KnowledgeWrites:    []KnowledgeWrite{},
	}

	// 1. Execute exit hook for fromState
	exitInput := input
	exitInput.FromState = fromState
	exitInput.ToState = toState
	exitResult := r.ExecuteExitHooks(ctx, fromState, exitInput)
	if !exitResult.Success {
		return exitResult
	}
	result.ExecutedHooks = append(result.ExecutedHooks, exitResult.ExecutedHooks...)
	result.FinalTaskContext = exitResult.FinalTaskContext
	result.FinalPluginContext = exitResult.FinalPluginContext
	result.KnowledgeWrites = append(result.KnowledgeWrites, exitResult.KnowledgeWrites...)

	// 2. Execute transition hook
	transitionInput := input
	transitionInput.FromState = fromState
	transitionInput.ToState = toState
	transitionInput.TaskContext = result.FinalTaskContext
	transitionInput.PluginContext = result.FinalPluginContext
	transitionResult := r.ExecuteTransitionHooks(ctx, fromState, toState, transitionInput)
	if !transitionResult.Success {
		return transitionResult
	}
	result.ExecutedHooks = append(result.ExecutedHooks, transitionResult.ExecutedHooks...)
	result.FinalTaskContext = transitionResult.FinalTaskContext
	result.FinalPluginContext = transitionResult.FinalPluginContext
	result.KnowledgeWrites = append(result.KnowledgeWrites, transitionResult.KnowledgeWrites...)

	// 3. Execute enter hook for toState
	enterInput := input
	enterInput.FromState = fromState
	enterInput.ToState = toState
	enterInput.TaskContext = result.FinalTaskContext
	enterInput.PluginContext = result.FinalPluginContext
	enterResult := r.ExecuteEnterHooks(ctx, toState, enterInput)
	if !enterResult.Success {
		return enterResult
	}
	result.ExecutedHooks = append(result.ExecutedHooks, enterResult.ExecutedHooks...)
	result.FinalTaskContext = enterResult.FinalTaskContext
	result.FinalPluginContext = enterResult.FinalPluginContext
	result.KnowledgeWrites = append(result.KnowledgeWrites, enterResult.KnowledgeWrites...)

	return result
}

// Common hook executors

// NoOpHook is a hook that does nothing
func NoOpHook(ctx context.Context, input HookInput) (HookOutput, error) {
	return HookOutput{
		Success: true,
	}, nil
}

// LoggingHook logs the hook execution
func LoggingHook(logger func(format string, args ...interface{})) HookExecutor {
	return func(ctx context.Context, input HookInput) (HookOutput, error) {
		logger("Hook executed: task=%s from=%s to=%s trigger=%s",
			input.TaskID, input.FromState, input.ToState, input.Trigger)
		return HookOutput{
			Success: true,
		}, nil
	}
}

// TimeoutHook wraps a hook with a timeout
func TimeoutHook(executor HookExecutor, timeout time.Duration) HookExecutor {
	return func(ctx context.Context, input HookInput) (HookOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		done := make(chan HookOutput, 1)
		errChan := make(chan error, 1)

		go func() {
			output, err := executor(ctx, input)
			if err != nil {
				errChan <- err
				return
			}
			done <- output
		}()

		select {
		case output := <-done:
			return output, nil
		case err := <-errChan:
			return HookOutput{}, err
		case <-ctx.Done():
			return HookOutput{}, fmt.Errorf("hook timed out after %v", timeout)
		}
	}
}
