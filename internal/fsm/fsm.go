package fsm

import "fmt"

type Definition struct {
	InitialState string
	States       []string
	Transitions  []Transition
}

type Transition struct {
	From    string
	To      string
	Trigger string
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
