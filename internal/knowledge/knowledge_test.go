package knowledge_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/knowledge"
)

// TestKnowledge_CreateSnapshot verifies knowledge version creation
func TestKnowledge_CreateSnapshot(t *testing.T) {
	ctx := context.Background()
	store := knowledge.NewMemoryStore()
	manager := knowledge.NewManager(store)

	schema := knowledge.Schema{
		Version: "1.0",
		EntityTypes: []knowledge.EntityType{
			{
				Name: "player",
				Fields: []knowledge.Field{
					{Name: "name", Type: "string", Required: true},
					{Name: "score", Type: "int", Required: false},
				},
			},
		},
	}

	payload, _ := json.Marshal(map[string]interface{}{"name": "Alice", "score": 100})

	req := knowledge.WriteRequest{
		TaskID:   "task-1",
		PluginID: "plugin-1",
		Writes: []knowledge.Write{
			{EntityType: "player", EntityID: "player-1", Payload: payload},
		},
	}

	version, err := manager.CreateSnapshot(ctx, req, schema)
	if err != nil {
		t.Fatal(err)
	}
	if version.ID == "" {
		t.Fatal("expected version ID")
	}
	if version.Frozen {
		t.Fatal("expected unfrozen version")
	}
	if version.TaskID != "task-1" {
		t.Fatalf("expected task-1, got %s", version.TaskID)
	}
}

// TestKnowledge_GetSnapshot verifies snapshot retrieval
func TestKnowledge_GetSnapshot(t *testing.T) {
	ctx := context.Background()
	store := knowledge.NewMemoryStore()
	manager := knowledge.NewManager(store)

	schema := knowledge.Schema{Version: "1.0", EntityTypes: []knowledge.EntityType{}}
	payload, _ := json.Marshal(map[string]interface{}{"name": "Bob"})

	version, err := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:   "task-2",
		PluginID: "plugin-1",
		Writes: []knowledge.Write{
			{EntityType: "player", EntityID: "player-2", Payload: payload},
		},
	}, schema)
	if err != nil {
		t.Fatal(err)
	}

	snapshot, err := manager.GetSnapshot(ctx, version.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.ReadOnly {
		t.Fatal("expected read-only for unfrozen snapshot")
	}
	if len(snapshot.Records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(snapshot.Records))
	}
}

// TestKnowledge_FreezeVersion verifies version freezing
func TestKnowledge_FreezeVersion(t *testing.T) {
	ctx := context.Background()
	store := knowledge.NewMemoryStore()
	manager := knowledge.NewManager(store)

	schema := knowledge.Schema{Version: "1.0", EntityTypes: []knowledge.EntityType{}}
	version, _ := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:   "task-3",
		PluginID: "plugin-1",
	}, schema)

	if version.Frozen {
		t.Fatal("expected unfrozen")
	}

	err := manager.FreezeVersion(ctx, version.ID)
	if err != nil {
		t.Fatal(err)
	}

	v2, _ := store.GetVersion(ctx, version.ID)
	if !v2.Frozen {
		t.Fatal("expected frozen version")
	}
}

// TestKnowledge_WriteToFrozenFails verifies frozen version rejection
func TestKnowledge_WriteToFrozenFails(t *testing.T) {
	ctx := context.Background()
	store := knowledge.NewMemoryStore()
	manager := knowledge.NewManager(store)

	schema := knowledge.Schema{Version: "1.0", EntityTypes: []knowledge.EntityType{}}
	v1, _ := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:   "task-4",
		PluginID: "plugin-1",
	}, schema)
	manager.FreezeVersion(ctx, v1.ID)

	payload, _ := json.Marshal(map[string]interface{}{"name": "New"})

	_, err := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:         "task-4",
		PluginID:       "plugin-1",
		CurrentVersion: v1.ID,
		Writes: []knowledge.Write{
			{EntityType: "player", EntityID: "new", Payload: payload},
		},
	}, schema)
	if err == nil {
		t.Fatal("expected error writing to frozen version")
	}
}

// TestKnowledge_RollbackValidation verifies rollback safety check
func TestKnowledge_RollbackValidation(t *testing.T) {
	ctx := context.Background()
	store := knowledge.NewMemoryStore()
	manager := knowledge.NewManager(store)

	schema := knowledge.Schema{Version: "1.0", EntityTypes: []knowledge.EntityType{}}
	p1, _ := json.Marshal(map[string]interface{}{"name": "v1"})
	p2, _ := json.Marshal(map[string]interface{}{"name": "v2", "extra": "data"})

	v1, _ := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:   "task-5",
		PluginID: "plugin-1",
		Writes: []knowledge.Write{
			{EntityType: "player", EntityID: "p1", Payload: p1},
		},
	}, schema)

	v2, _ := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:         "task-5",
		PluginID:       "plugin-1",
		CurrentVersion: v1.ID,
		Writes: []knowledge.Write{
			{EntityType: "player", EntityID: "p2", Payload: p2},
		},
	}, schema)

	// Rolling back from v2 to v1 should be safe (no lost references)
	err := manager.ValidateRollback(ctx, v2.ID, v1.ID)
	if err != nil {
		t.Fatalf("rollback should be safe: %v", err)
	}
}

// TestKnowledge_VersionChain verifies version ancestry
func TestKnowledge_VersionChain(t *testing.T) {
	ctx := context.Background()
	store := knowledge.NewMemoryStore()
	manager := knowledge.NewManager(store)

	schema := knowledge.Schema{Version: "1.0", EntityTypes: []knowledge.EntityType{}}
	p1, _ := json.Marshal(map[string]interface{}{"v": 1})
	p2, _ := json.Marshal(map[string]interface{}{"v": 2})
	p3, _ := json.Marshal(map[string]interface{}{"v": 3})

	v1, _ := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:   "task-6",
		PluginID: "plugin-1",
		Writes:   []knowledge.Write{{EntityType: "x", EntityID: "x1", Payload: p1}},
	}, schema)

	v2, _ := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:         "task-6",
		PluginID:       "plugin-1",
		CurrentVersion: v1.ID,
		Writes:         []knowledge.Write{{EntityType: "x", EntityID: "x2", Payload: p2}},
	}, schema)

	v3, _ := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:         "task-6",
		PluginID:       "plugin-1",
		CurrentVersion: v2.ID,
		Writes:         []knowledge.Write{{EntityType: "x", EntityID: "x3", Payload: p3}},
	}, schema)

	if v3.ParentVersion != v2.ID {
		t.Fatalf("expected parent %s, got %s", v2.ID, v3.ParentVersion)
	}
	if v2.ParentVersion != v1.ID {
		t.Fatalf("expected parent %s, got %s", v1.ID, v2.ParentVersion)
	}
}

// TestKnowledge_KnowledgeContext verifies knowledge context for plugins
func TestKnowledge_KnowledgeContext(t *testing.T) {
	ctx := context.Background()
	store := knowledge.NewMemoryStore()
	manager := knowledge.NewManager(store)

	schema := knowledge.Schema{Version: "1.0", EntityTypes: []knowledge.EntityType{}}
	payload, _ := json.Marshal(map[string]interface{}{"name": "PluginTest"})

	version, _ := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:   "task-7",
		PluginID: "plugin-1",
		Writes: []knowledge.Write{
			{EntityType: "entity", EntityID: "e1", Payload: payload},
		},
	}, schema)

	kc := manager.NewKnowledgeContext(version.ID, true)

	data, err := kc.Get(ctx, "entity", "e1")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) == "" {
		t.Fatal("expected data")
	}

	// Read-only context should report true
	if !kc.IsReadOnly() {
		t.Fatal("expected read-only")
	}
}


// TestKnowledge_Rollback verifies full rollback cycle: creates versions,
// validates safety, executes rollback, and confirms audit trail.
func TestKnowledge_Rollback(t *testing.T) {
	ctx := context.Background()
	store := knowledge.NewMemoryStore()
	manager := knowledge.NewManager(store)

	schema := knowledge.Schema{Version: "1.0", EntityTypes: []knowledge.EntityType{}}

	// Create three versions with different data.
	p1, _ := json.Marshal(map[string]interface{}{"name": "first", "value": 1})
	p2, _ := json.Marshal(map[string]interface{}{"name": "second", "value": 2})
	p3, _ := json.Marshal(map[string]interface{}{"name": "third", "value": 3})

	v1, err := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:   "task-rb",
		PluginID: "plugin-1",
		Writes:   []knowledge.Write{{EntityType: "item", EntityID: "a", Payload: p1}},
	}, schema)
	if err != nil {
		t.Fatal(err)
	}

	v2, err := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:         "task-rb",
		PluginID:       "plugin-1",
		CurrentVersion: v1.ID,
		Writes:         []knowledge.Write{{EntityType: "item", EntityID: "b", Payload: p2}},
	}, schema)
	if err != nil {
		t.Fatal(err)
	}

	v3, err := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID:         "task-rb",
		PluginID:       "plugin-1",
		CurrentVersion: v2.ID,
		Writes:         []knowledge.Write{{EntityType: "item", EntityID: "c", Payload: p3}},
	}, schema)
	if err != nil {
		t.Fatal(err)
	}

	// Rollback from v3 to v1.
	rollback, err := manager.Rollback(ctx, "task-rb", "plugin-1", v3.ID, v1.ID, "test rollback")
	if err != nil {
		t.Fatal(err)
	}

	// Rollback must create a new version with v3's ID as parent.
	if rollback.ID == "" {
		t.Fatal("expected rollback version ID")
	}
	if rollback.ParentVersion != v3.ID {
		t.Fatalf("expected parent %s, got %s", v3.ID, rollback.ParentVersion)
	}

	// v3 must now be frozen (audit trail).
	v3check, err := store.GetVersion(ctx, v3.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !v3check.Frozen {
		t.Fatal("expected v3 to be frozen after rollback")
	}

	// Rollback version must contain v1's records.
	snap, err := manager.GetSnapshot(ctx, rollback.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Records) != 1 {
		t.Fatalf("expected 1 record in rollback snapshot, got %d", len(snap.Records))
	}
	if snap.Records[0].EntityID != "a" {
		t.Fatalf("expected entity 'a', got %s", snap.Records[0].EntityID)
	}
}

// TestKnowledge_RollbackUnsafeRejects verifies that rollback to a version
// that is not an ancestor is rejected.
func TestKnowledge_RollbackUnsafeRejects(t *testing.T) {
	ctx := context.Background()
	store := knowledge.NewMemoryStore()
	manager := knowledge.NewManager(store)

	schema := knowledge.Schema{Version: "1.0", EntityTypes: []knowledge.EntityType{}}
	p, _ := json.Marshal(map[string]interface{}{"name": "a"})

	v1, _ := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID: "task-ua", Writes: []knowledge.Write{{EntityType: "x", EntityID: "1", Payload: p}},
	}, schema)
	v2, _ := manager.CreateSnapshot(ctx, knowledge.WriteRequest{
		TaskID: "task-ua", Writes: []knowledge.Write{{EntityType: "x", EntityID: "2", Payload: p}},
	}, schema)

	// Rollback v2 -> v1 (valid ancestor chain — different from v1 parent chain).
	// Actually both have no parent, so rollback should fail.
	err := manager.ValidateRollback(ctx, v2.ID, v1.ID)
	if err == nil {
		t.Fatal("expected rollback validation to fail: v1 is not ancestor of v2")
	}
}
