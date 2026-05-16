package fsm

import (
	"context"
	"errors"
	"fmt"
	"os"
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
	TaskID            string
	FromState         string
	ToState           string
	Trigger           string
	TaskContext       map[string]interface{}
	PluginContext     map[string]interface{}
	KnowledgeVersion  string
	TransitionAttempt int
}

// HookOutput is the result of executing a hook
type HookOutput struct {
	Success          bool
	NewTaskContext   map[string]interface{}
	NewPluginContext map[string]interface{}
	KnowledgeWrites  []KnowledgeWrite
	Error            error
	RollbackFn       func(ctx context.Context) error // Optional rollback for this hook
}

// KnowledgeWrite represents a write to the knowledge layer
type KnowledgeWrite struct {
	EntityType string
	EntityID   string
	Payload    []byte
}

// HookResult is the result of executing hooks
type HookResult struct {
	Success            bool
	ExecutedHooks      []string
	FailedHook         string
	Error              error
	FinalTaskContext   map[string]interface{}
	FinalPluginContext map[string]interface{}
	KnowledgeWrites    []KnowledgeWrite
}

// HookTransaction tracks hook execution for rollback support
type HookTransaction struct {
	ExecutedHooks []string
	Writes        []KnowledgeWrite
	ContextBefore map[string]interface{}
	ContextAfter  map[string]interface{}
	Completed     bool
	RollbackFns   []struct {
		Name string
		Fn   func(ctx context.Context) error
	}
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
	result, _ := r.ExecuteFullTransitionWithTx(ctx, fromState, toState, input)
	return result
}

// ExecuteFullTransitionWithTx executes all hooks for a transition with transaction support.
// It tracks executed hooks and their rollback functions, allowing rollback on failure.
func (r *HookRegistry) ExecuteFullTransitionWithTx(ctx context.Context, fromState, toState string, input HookInput) (HookResult, *HookTransaction) {
	tx := &HookTransaction{
		ExecutedHooks: []string{},
		Writes:        []KnowledgeWrite{},
		ContextBefore: copyMap(input.TaskContext),
		ContextAfter:  nil,
		Completed:     false,
		RollbackFns: []struct {
			Name string
			Fn   func(ctx context.Context) error
		}{},
	}

	result := HookResult{
		Success:            true,
		ExecutedHooks:      []string{},
		FinalTaskContext:   input.TaskContext,
		FinalPluginContext: input.PluginContext,
		KnowledgeWrites:    []KnowledgeWrite{},
	}

	// Helper to execute a single hook and track it in the transaction
	executeAndTrack := func(hook Hook, hookInput HookInput) (HookOutput, error) {
		output, err := hook.Execute(ctx, hookInput)
		if err != nil {
			return output, err
		}
		if !output.Success {
			return output, nil
		}
		// Track successful execution
		tx.ExecutedHooks = append(tx.ExecutedHooks, hook.Name)
		tx.Writes = append(tx.Writes, output.KnowledgeWrites...)
		if output.RollbackFn != nil {
			tx.RollbackFns = append(tx.RollbackFns, struct {
				Name string
				Fn   func(ctx context.Context) error
			}{Name: hook.Name, Fn: output.RollbackFn})
		}
		return output, nil
	}

	// 1. Execute exit hook for fromState
	exitInput := input
	exitInput.FromState = fromState
	exitInput.ToState = toState
	if hook, ok := r.GetExitHook(fromState); ok {
		output, err := executeAndTrack(hook, exitInput)
		if err != nil {
			result.Success = false
			result.FailedHook = hook.Name
			result.Error = fmt.Errorf("exit hook %q failed: %w", hook.Name, err)
			return result, tx
		}
		if !output.Success {
			result.Success = false
			result.FailedHook = hook.Name
			result.Error = fmt.Errorf("exit hook %q returned failure", hook.Name)
			return result, tx
		}
		if output.NewTaskContext != nil {
			result.FinalTaskContext = output.NewTaskContext
		}
		if output.NewPluginContext != nil {
			result.FinalPluginContext = output.NewPluginContext
		}
		result.KnowledgeWrites = append(result.KnowledgeWrites, output.KnowledgeWrites...)
	}

	// 2. Execute transition hook
	transitionInput := input
	transitionInput.FromState = fromState
	transitionInput.ToState = toState
	transitionInput.TaskContext = result.FinalTaskContext
	transitionInput.PluginContext = result.FinalPluginContext
	if hook, ok := r.GetTransitionHook(fromState, toState); ok {
		output, err := executeAndTrack(hook, transitionInput)
		if err != nil {
			result.Success = false
			result.FailedHook = hook.Name
			result.Error = fmt.Errorf("transition hook %q failed: %w", hook.Name, err)
			return result, tx
		}
		if !output.Success {
			result.Success = false
			result.FailedHook = hook.Name
			result.Error = fmt.Errorf("transition hook %q returned failure", hook.Name)
			return result, tx
		}
		if output.NewTaskContext != nil {
			result.FinalTaskContext = output.NewTaskContext
		}
		if output.NewPluginContext != nil {
			result.FinalPluginContext = output.NewPluginContext
		}
		result.KnowledgeWrites = append(result.KnowledgeWrites, output.KnowledgeWrites...)
	}

	// 3. Execute enter hook for toState
	enterInput := input
	enterInput.FromState = fromState
	enterInput.ToState = toState
	enterInput.TaskContext = result.FinalTaskContext
	enterInput.PluginContext = result.FinalPluginContext
	if hook, ok := r.GetEnterHook(toState); ok {
		output, err := executeAndTrack(hook, enterInput)
		if err != nil {
			result.Success = false
			result.FailedHook = hook.Name
			result.Error = fmt.Errorf("enter hook %q failed: %w", hook.Name, err)
			return result, tx
		}
		if !output.Success {
			result.Success = false
			result.FailedHook = hook.Name
			result.Error = fmt.Errorf("enter hook %q returned failure", hook.Name)
			return result, tx
		}
		if output.NewTaskContext != nil {
			result.FinalTaskContext = output.NewTaskContext
		}
		if output.NewPluginContext != nil {
			result.FinalPluginContext = output.NewPluginContext
		}
		result.KnowledgeWrites = append(result.KnowledgeWrites, output.KnowledgeWrites...)
	}

	// All hooks executed successfully
	result.ExecutedHooks = tx.ExecutedHooks
	tx.Completed = true
	tx.ContextAfter = copyMap(result.FinalTaskContext)

	return result, tx
}

// Rollback rolls back all executed hooks in reverse order
func (tx *HookTransaction) Rollback(ctx context.Context) error {
	if tx.Completed {
		return nil
	}

	var errs []error
	// Iterate in reverse order
	for i := len(tx.RollbackFns) - 1; i >= 0; i-- {
		rb := tx.RollbackFns[i]
		if rb.Fn == nil {
			fmt.Fprintf(os.Stderr, "WARNING: no rollback function for hook %q\n", rb.Name)
			continue
		}
		if err := rb.Fn(ctx); err != nil {
			errs = append(errs, fmt.Errorf("rollback of hook %q failed: %w", rb.Name, err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("rollback encountered %d error(s): %v", len(errs), errors.Join(errs...))
	}
	return nil
}

// copyMap creates a shallow copy of a map
func copyMap(m map[string]interface{}) map[string]interface{} {
	if m == nil {
		return nil
	}
	result := make(map[string]interface{}, len(m))
	for k, v := range m {
		result[k] = v
	}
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
