package fsm

import "testing"

func TestValidateDefinitionRejectsMissingInitialState(t *testing.T) {
	err := ValidateDefinition(Definition{
		States: []string{"created"},
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestEngineNextReturnsFirstTransitionFromState(t *testing.T) {
	engine, err := NewEngine(Definition{
		InitialState: "created",
		States:       []string{"created", "running"},
		Transitions: []Transition{
			{From: "created", To: "running", Trigger: "start"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	next, ok := engine.Next("created")
	if !ok {
		t.Fatal("expected next transition")
	}
	if next.To != "running" {
		t.Fatalf("expected running, got %s", next.To)
	}
}
