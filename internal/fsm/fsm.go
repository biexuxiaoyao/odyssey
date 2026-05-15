package fsm

import "fmt"

// Definition defines the structure of a finite state machine
type Definition struct {
	InitialState string
	States       []string
	Transitions  []Transition
	Version      string // State schema version for compatibility
}

// Transition defines a state transition with optional guards
type Transition struct {
	From        string
	To          string
	Trigger     string
	GuardNames  []string // Names of guard conditions that must pass
	Description string
}

type Engine struct {
	def Definition
}

func NewEngine(def Definition) (*Engine, error) {
	if err := ValidateDefinition(def); err != nil {
		return nil, err
	}
	return &Engine{def: def}, nil
}

func (e *Engine) Next(state string) (Transition, bool) {
	for _, transition := range e.def.Transitions {
		if transition.From == state {
			return transition, true
		}
	}
	return Transition{}, false
}

func HasState(def Definition, state string) bool {
	for _, declared := range def.States {
		if declared == state {
			return true
		}
	}
	return false
}

func ValidateDefinition(def Definition) error {
	if def.InitialState == "" {
		return fmt.Errorf("initial state is required")
	}
	states := make(map[string]struct{}, len(def.States))
	for _, state := range def.States {
		if state == "" {
			return fmt.Errorf("state cannot be empty")
		}
		states[state] = struct{}{}
	}
	if _, ok := states[def.InitialState]; !ok {
		return fmt.Errorf("initial state %q is not declared", def.InitialState)
	}
	for _, transition := range def.Transitions {
		if _, ok := states[transition.From]; !ok {
			return fmt.Errorf("transition from undeclared state %q", transition.From)
		}
		if _, ok := states[transition.To]; !ok {
			return fmt.Errorf("transition to undeclared state %q", transition.To)
		}
		if transition.Trigger == "" {
			return fmt.Errorf("transition %s -> %s missing trigger", transition.From, transition.To)
		}
	}
	return nil
}
