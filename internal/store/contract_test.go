package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/scheduler"
)

type taskCheckpointLeaseStore interface {
	runtime.TaskStore
	runtime.CheckpointStore
	runtime.LeaseStore
}

func contractStores(t *testing.T) []struct {
	name  string
	store taskCheckpointLeaseStore
} {
	fileStore, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stores := []struct {
		name  string
		store taskCheckpointLeaseStore
	}{
		{name: "memory", store: NewMemoryStore()},
		{name: "file", store: fileStore},
	}

	// Include PostgresStore if PG_TEST_DSN env var is set.
	if pgDSN := os.Getenv("PG_TEST_DSN"); pgDSN != "" {
		pgStore, err := NewPostgresStore(context.Background(), pgDSN)
		if err != nil {
			t.Fatalf("failed to connect postgres for tests: %v", err)
		}
		t.Cleanup(func() { pgStore.Close() })

		// Clean all tables so each test run starts fresh.
		if err := pgStore.ResetTestData(context.Background()); err != nil {
			t.Fatalf("reset postgres test data: %v", err)
		}

		stores = append(stores, struct {
			name  string
			store taskCheckpointLeaseStore
		}{name: "postgres", store: pgStore})
	}

	return stores
}

func TestStoresGetCheckpointByID(t *testing.T) {
	for _, tt := range contractStores(t) {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			stores := tt.store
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

func TestStoresFenceTaskUpdatesWithLeaseToken(t *testing.T) {
	for _, tt := range contractStores(t) {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			stores := tt.store
			task := runtime.Task{ID: "task_lease", CurrentState: "created", Status: runtime.TaskStatusPending}
			if err := stores.CreateTask(ctx, task); err != nil {
				t.Fatal(err)
			}
			lease := scheduler.NewLease(task.ID, "lease_1", "worker_1", now, time.Minute)
			if err := stores.AcquireLease(ctx, lease, now); err != nil {
				t.Fatal(err)
			}
			task.CurrentState = "running"
			if err := stores.UpdateTaskWithLease(ctx, task, "wrong_token"); err == nil {
				t.Fatal("expected stale lease update to fail")
			}
			if err := stores.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStoresRejectActiveLeaseAndAllowExpiredTakeover(t *testing.T) {
	for _, tt := range contractStores(t) {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			stores := tt.store
			first := scheduler.NewLease("task_takeover", "lease_1", "worker_1", now, time.Minute)
			if err := stores.AcquireLease(ctx, first, now); err != nil {
				t.Fatal(err)
			}
			second := scheduler.NewLease("task_takeover", "lease_2", "worker_2", now.Add(10*time.Second), time.Minute)
			if err := stores.AcquireLease(ctx, second, now.Add(10*time.Second)); err == nil {
				t.Fatal("expected active lease conflict")
			}
			if err := stores.AcquireLease(ctx, second, now.Add(2*time.Minute)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStoresRenewLeaseExtendsHeartbeatAndExpiry(t *testing.T) {
	for _, tt := range contractStores(t) {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			stores := tt.store
			lease := scheduler.NewLease("task_renew", "lease_1", "worker_1", now, time.Minute)
			if err := stores.AcquireLease(ctx, lease, now); err != nil {
				t.Fatal(err)
			}
			renewedAt := now.Add(30 * time.Second)
			renewed, err := stores.RenewLease(ctx, lease.TaskID, lease.LeaseToken, renewedAt, 2*time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			if !renewed.HeartbeatAt.Equal(renewedAt) {
				t.Fatalf("expected heartbeat at %s, got %s", renewedAt, renewed.HeartbeatAt)
			}
			if !renewed.ExpiresAt.Equal(renewedAt.Add(2 * time.Minute)) {
				t.Fatalf("unexpected expiry: %s", renewed.ExpiresAt)
			}
		})
	}
}

func TestStoresRejectRenewWithStaleOrExpiredLease(t *testing.T) {
	for _, tt := range contractStores(t) {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			stores := tt.store
			lease := scheduler.NewLease("task_bad_renew", "lease_1", "worker_1", now, time.Minute)
			if err := stores.AcquireLease(ctx, lease, now); err != nil {
				t.Fatal(err)
			}
			if _, err := stores.RenewLease(ctx, lease.TaskID, "wrong_token", now.Add(10*time.Second), time.Minute); err == nil {
				t.Fatal("expected stale renew to fail")
			}
			if _, err := stores.RenewLease(ctx, lease.TaskID, lease.LeaseToken, now.Add(2*time.Minute), time.Minute); err == nil {
				t.Fatal("expected expired renew to fail")
			}
		})
	}
}
