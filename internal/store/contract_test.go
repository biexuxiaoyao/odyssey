package store

import (
	"context"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/runtime"
)

func TestStoresGetCheckpointByID(t *testing.T) {
	tests := []struct {
		name  string
		store func(t *testing.T) interface {
			runtime.TaskStore
			runtime.CheckpointStore
		}
	}{
		{
			name: "memory",
			store: func(t *testing.T) interface {
				runtime.TaskStore
				runtime.CheckpointStore
			} {
				return NewMemoryStore()
			},
		},
		{
			name: "file",
			store: func(t *testing.T) interface {
				runtime.TaskStore
				runtime.CheckpointStore
			} {
				fileStore, err := NewFileStore(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				return fileStore
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			stores := tt.store(t)
			task := runtime.Task{
				ID:           "task_restore",
				CurrentState: "created",
				Status:       runtime.TaskStatusPending,
			}
			if err := stores.CreateTask(ctx, task); err != nil {
				t.Fatal(err)
			}
			cp := checkpoint.New("chk_restore", task.ID, checkpoint.AfterTransition, "running").WithLastEventID("evt_1")
			if err := stores.CreateCheckpoint(ctx, cp); err != nil {
				t.Fatal(err)
			}
			got, err := stores.GetCheckpoint(ctx, task.ID, cp.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != cp.ID || got.State != "running" || got.LastEventID != "evt_1" {
				t.Fatalf("unexpected checkpoint: %#v", got)
			}
		})
	}
}
