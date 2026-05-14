package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/odyssey-ai/odyssey/examples/plugins/hello-world"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

func main() {
	ctx := context.Background()
	stores := newStores()
	rt := runtime.New(stores, stores, stores)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input: map[string]string{
			"message": "hello odyssey",
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("task=%s status=%s state=%s events=%d checkpoints=%d dlq=%d\n",
		result.Task.ID,
		result.Task.Status,
		result.Task.CurrentState,
		len(result.Events),
		len(result.Checkpoints),
		len(result.DLQItems),
	)
}

func newStores() interface {
	runtime.TaskStore
	runtime.EventStore
	runtime.CheckpointStore
} {
	dir := os.Getenv("ODYSSEY_STORE_DIR")
	if dir == "" {
		return store.NewMemoryStore()
	}
	fileStore, err := store.NewFileStore(dir)
	if err != nil {
		log.Fatal(err)
	}
	return fileStore
}
