package main

import (
	"context"
	"fmt"
	"log"

	"github.com/odyssey-ai/odyssey/examples/plugins/hello-world"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

func main() {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem, mem, mem)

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
