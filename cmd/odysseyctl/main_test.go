package main

import (
	"context"
	"errors"
	"flag"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

func TestRunRequiresCommand(t *testing.T) {
	err := run(context.Background(), []string{"--store", t.TempDir()})
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("expected help error, got %v", err)
	}
}

func TestRunRestoreCommand(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	fileStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	task := runtime.Task{
		ID:            "task_restore_cli",
		PluginID:      helloPluginID,
		PluginVersion: "0.1.0",
		Status:        runtime.TaskStatusDone,
		CurrentState:  "completed",
	}
	if err := fileStore.CreateTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	if err := fileStore.AppendEvent(ctx, events.New(task.ID, events.TaskCompleted, map[string]string{"state": "completed"})); err != nil {
		t.Fatal(err)
	}
	if err := fileStore.CreateCheckpoint(ctx, checkpoint.New("chk_restore_cli", task.ID, checkpoint.AfterTransition, "running").WithLastEventID("evt_1")); err != nil {
		t.Fatal(err)
	}

	if err := run(ctx, []string{"--store", dir, "restore", task.ID, "chk_restore_cli"}); err != nil {
		t.Fatal(err)
	}

	restoredStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := restoredStore.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Status != runtime.TaskStatusPaused {
		t.Fatalf("expected paused, got %s", restored.Status)
	}
	if restored.CurrentState != "running" {
		t.Fatalf("expected running, got %s", restored.CurrentState)
	}
	taskEvents, err := restoredStore.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if taskEvents[len(taskEvents)-1].Type != events.TaskRestored {
		t.Fatalf("expected restored event, got %s", taskEvents[len(taskEvents)-1].Type)
	}
}

func TestRunResumeCommand(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	fileStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	task := runtime.Task{
		ID:            "task_resume_cli",
		PluginID:      helloPluginID,
		PluginVersion: "0.1.0",
		Status:        runtime.TaskStatusPaused,
		CurrentState:  "running",
	}
	if err := fileStore.CreateTask(ctx, task); err != nil {
		t.Fatal(err)
	}

	if err := run(ctx, []string{"--store", dir, "resume", task.ID}); err != nil {
		t.Fatal(err)
	}

	resumedStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := resumedStore.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != runtime.TaskStatusPending {
		t.Fatalf("expected pending, got %s", resumed.Status)
	}
	if resumed.CurrentState != "running" {
		t.Fatalf("expected running, got %s", resumed.CurrentState)
	}
	taskEvents, err := resumedStore.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if taskEvents[len(taskEvents)-1].Type != events.TaskResumed {
		t.Fatalf("expected resumed event, got %s", taskEvents[len(taskEvents)-1].Type)
	}
}

const helloPluginID = "example.hello-world"
