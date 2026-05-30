package checkpoint

import (
	"testing"
)

func TestCheckpoint_New(t *testing.T) {
	cp := New("chk-1", "task-1", BeforeTransition, "running")
	if cp.ID != "chk-1" {
		t.Fatalf("expected chk-1, got %s", cp.ID)
	}
	if cp.Type != BeforeTransition {
		t.Fatalf("expected before_transition, got %s", cp.Type)
	}
	if cp.State != "running" {
		t.Fatalf("expected running, got %s", cp.State)
	}
	if cp.CreatedAt.IsZero() {
		t.Fatal("expected non-zero CreatedAt")
	}
}

func TestCheckpoint_ChainMethods(t *testing.T) {
	cp := New("chk-2", "task-2", AfterTransition, "done").
		WithLastEventID("evt_42").
		WithLastSequenceNo(7).
		WithFSMVersion("1.0").
		WithPlugin("test.plugin", "0.1.0").
		WithChecksum("abc123").
		WithCreatedBy("operator")

	if cp.LastEventID != "evt_42" {
		t.Fatalf("expected evt_42, got %s", cp.LastEventID)
	}
	if cp.LastSequenceNo != 7 {
		t.Fatalf("expected 7, got %d", cp.LastSequenceNo)
	}
	if cp.FSMVersion != "1.0" {
		t.Fatalf("expected 1.0, got %s", cp.FSMVersion)
	}
	if cp.PluginID != "test.plugin" {
		t.Fatalf("expected test.plugin, got %s", cp.PluginID)
	}
	if cp.Checksum != "abc123" {
		t.Fatalf("expected abc123, got %s", cp.Checksum)
	}
	if cp.CreatedBy != "operator" {
		t.Fatalf("expected operator, got %s", cp.CreatedBy)
	}
}

func TestCheckpoint_InvocationRefs(t *testing.T) {
	cp := New("chk-4", "task-4", AfterTransition, "running").
		WithInvocationRefs([]string{"inv-1", "inv-2"})

	if len(cp.InvocationRefs) != 2 {
		t.Fatalf("expected 2 refs, got %d", len(cp.InvocationRefs))
	}
	if cp.InvocationRefs[0] != "inv-1" {
		t.Fatalf("expected inv-1, got %s", cp.InvocationRefs[0])
	}
}
