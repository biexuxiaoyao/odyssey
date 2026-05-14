package store

import (
	"context"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/dlq"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/scheduler"
)

func TestFileStorePersistsTaskEventsCheckpointsAndDLQ(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	createdAt := time.Date(2026, 5, 14, 12, 0, 0, 0, time.UTC)

	first, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	task := runtime.Task{
		ID:            "task_1",
		PluginID:      "plugin.test",
		PluginVersion: "0.1.0",
		Status:        runtime.TaskStatusPending,
		CurrentState:  "created",
		Input:         map[string]string{"message": "hello"},
		CreatedAt:     createdAt,
		UpdatedAt:     createdAt,
	}
	if err := first.CreateTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	if err := first.AppendEvent(ctx, events.New(task.ID, events.TaskCreated, map[string]string{"state": "created"})); err != nil {
		t.Fatal(err)
	}
	if err := first.CreateCheckpoint(ctx, checkpoint.New("chk_1", task.ID, checkpoint.BeforeTransition, "created").WithLastEventID("evt_1")); err != nil {
		t.Fatal(err)
	}
	if err := first.EnqueueDLQ(ctx, dlq.New("dlq_1", task.ID, "created", assertErr("boom"))); err != nil {
		t.Fatal(err)
	}
	if err := first.SaveInvocation(ctx, testInvocation("inv_1", task.ID)); err != nil {
		t.Fatal(err)
	}
	if err := first.AcquireLease(ctx, testLease(task.ID), createdAt); err != nil {
		t.Fatal(err)
	}
	if _, err := first.RenewLease(ctx, task.ID, "lease_1", createdAt.Add(time.Second), time.Minute); err != nil {
		t.Fatal(err)
	}

	second, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	gotTask, err := second.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotTask.ID != task.ID || gotTask.Input["message"] != "hello" {
		t.Fatalf("unexpected task after reload: %#v", gotTask)
	}
	gotTasks, err := second.ListTasks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotTasks) != 1 || gotTasks[0].ID != task.ID {
		t.Fatalf("unexpected task list after reload: %#v", gotTasks)
	}
	gotEvents, err := second.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotEvents) != 1 || gotEvents[0].ID != "evt_1" {
		t.Fatalf("unexpected events after reload: %#v", gotEvents)
	}
	gotCheckpoints, err := second.ListCheckpoints(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotCheckpoints) != 1 || gotCheckpoints[0].ID != "chk_1" || gotCheckpoints[0].LastEventID != "evt_1" {
		t.Fatalf("unexpected checkpoints after reload: %#v", gotCheckpoints)
	}
	gotDLQ, err := second.ListDLQ(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotDLQ) != 1 || gotDLQ[0].Error != "boom" {
		t.Fatalf("unexpected DLQ after reload: %#v", gotDLQ)
	}
	gotInvocation, ok, err := second.GetInvocation(ctx, "inv_1")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || gotInvocation.TaskID != task.ID {
		t.Fatalf("unexpected invocation after reload: %#v ok=%v", gotInvocation, ok)
	}
	gotInvocations, err := second.ListInvocations(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotInvocations) != 1 || gotInvocations[0].Key != "inv_1" {
		t.Fatalf("unexpected invocations after reload: %#v", gotInvocations)
	}
	task.CurrentState = "running"
	if err := second.UpdateTaskWithLease(ctx, task, "lease_1"); err != nil {
		t.Fatal(err)
	}
}

type assertErr string

func (e assertErr) Error() string {
	return string(e)
}

func testInvocation(key string, taskID string) idempotency.Invocation {
	return idempotency.Invocation{
		Key:       key,
		TaskID:    taskID,
		State:     "created",
		Operation: "plugin.execute",
		InputHash: "input_hash",
		Status:    idempotency.InvocationCompleted,
		CreatedAt: time.Date(2026, 5, 14, 12, 0, 0, 0, time.UTC),
	}
}

func testLease(taskID string) scheduler.Lease {
	now := time.Date(2026, 5, 14, 12, 0, 0, 0, time.UTC)
	return scheduler.NewLease(taskID, "lease_1", "worker_1", now, time.Minute)
}
