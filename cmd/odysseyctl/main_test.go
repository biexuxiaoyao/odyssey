package main

import (
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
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

func TestRunPackListCommand(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := run(ctx, []string{"--store", dir, "pack", "list"}); err != nil {
		t.Fatalf("pack list: %v", err)
	}
}

func TestRunPackListJSON(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := run(ctx, []string{"--store", dir, "--format", "json", "pack", "list"}); err != nil {
		t.Fatalf("pack list json: %v", err)
	}
}

func TestRunPackValidateValid(t *testing.T) {
	dir := t.TempDir()
	manifestContent := []byte(`{"id":"validate.pack","name":"Validate Pack","version":"1.0.0"}`)
	if err := os.WriteFile(filepath.Join(dir, "pack.json"), manifestContent, 0644); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"--store", dir, "pack", "validate", dir}); err != nil {
		t.Fatalf("pack validate valid: %v", err)
	}
}

func TestRunPackValidateInvalid(t *testing.T) {
	dir := t.TempDir()
	manifestContent := []byte(`{"id":"","name":"Bad Pack","version":"1.0.0"}`)
	if err := os.WriteFile(filepath.Join(dir, "pack.json"), manifestContent, 0644); err != nil {
		t.Fatal(err)
	}
	err := run(context.Background(), []string{"--store", dir, "pack", "validate", dir})
	if err == nil {
		t.Fatal("expected error for invalid pack manifest")
	}
}

func TestRunPackValidateJSON(t *testing.T) {
	dir := t.TempDir()
	manifestContent := []byte(`{"id":"json.pack","name":"JSON Pack","version":"2.0.0","domain":"test"}`)
	if err := os.WriteFile(filepath.Join(dir, "pack.json"), manifestContent, 0644); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"--store", dir, "--format", "json", "pack", "validate", dir}); err != nil {
		t.Fatalf("pack validate json: %v", err)
	}
}

func TestRunPackValidateMultiple(t *testing.T) {
	dir := t.TempDir()
	pack1Dir := filepath.Join(dir, "pack1")
	os.MkdirAll(pack1Dir, 0755)
	os.WriteFile(filepath.Join(pack1Dir, "pack.json"), []byte(`{"id":"pack.one","name":"One","version":"1.0.0"}`), 0644)

	pack2Dir := filepath.Join(dir, "pack2")
	os.MkdirAll(pack2Dir, 0755)
	os.WriteFile(filepath.Join(pack2Dir, "pack.json"), []byte(`{"id":"","name":"Bad","version":"1.0.0"}`), 0644)

	err := run(context.Background(), []string{"--store", dir, "pack", "validate", pack1Dir, pack2Dir})
	if err == nil {
		t.Fatal("expected error when at least one manifest is invalid")
	}
}
