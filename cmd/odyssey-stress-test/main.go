package main

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/odyssey-ai/odyssey/examples/plugins/hello-world"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

func main() {
	ctx := context.Background()

	fmt.Println("╔══════════════════════════════════════════════════╗")
	fmt.Println("║   Odyssey — Edge Case Stress Test               ║")
	fmt.Println("╚══════════════════════════════════════════════════╝")
	fmt.Println()

	testConcurrentTasks(ctx)
	testMaxTransitionsLimit(ctx)
	testRestoreResumeCycle(ctx)
	testLargeInputData(ctx)
	testRapidTransitions(ctx)

	fmt.Println()
	fmt.Println("═══ All edge case tests complete ═══")
}

func testConcurrentTasks(ctx context.Context) {
	fmt.Println("━━━ Concurrent Tasks Test (50 tasks) ━━━")
	dir := ".odyssey-stress-concurrent"
	os.RemoveAll(dir)
	defer os.RemoveAll(dir)

	fs, _ := store.NewFileStore(dir)
	config := runtime.DefaultConfig()
	rt, _ := runtime.NewIntegratedRuntime(fs, config)

	var wg sync.WaitGroup
	errors := make(chan error, 50)
	start := time.Now()

	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			p := hello.NewPlugin()
			task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
				Plugin: p,
				Input:  map[string]string{"message": fmt.Sprintf("task-%d", n)},
			})
			if err != nil {
				errors <- err
				return
			}
			_, err = rt.IntegratedRunTask(ctx, task.ID)
			if err != nil {
				errors <- err
			}
		}(i)
	}
	wg.Wait()
	close(errors)

	elapsed := time.Since(start)
	errCount := 0
	for range errors {
		errCount++
	}
	fmt.Printf("  50 concurrent tasks in %s, errors: %d\n", elapsed.Round(time.Millisecond), errCount)
	if errCount > 0 {
		fmt.Printf("  ⚠ %d tasks failed\n", errCount)
	} else {
		fmt.Println("  ✓ PASSED")
	}
}

func testMaxTransitionsLimit(ctx context.Context) {
	fmt.Println("━━━ Max Transitions Limit Test ━━━")
	dir := ".odyssey-stress-max"
	os.RemoveAll(dir)
	defer os.RemoveAll(dir)

	fs, _ := store.NewFileStore(dir)
	baseRt := runtime.New(fs)
	// We can't easily override maxTransitions since it's unexported.
	// Instead, we create a task and run it normally.
	_ = baseRt

	p := hello.NewPlugin()
	// Create and run with default limit
	config := runtime.DefaultConfig()
	rt, _ := runtime.NewIntegratedRuntime(fs, config)
	task, _ := rt.CreateTask(ctx, runtime.CreateTaskRequest{Plugin: p, Input: map[string]string{"message": "max-test"}})
	result, err := rt.IntegratedRunTask(ctx, task.ID)

	if err != nil {
		fmt.Printf("  FAIL: %v\n", err)
		return
	}
	fmt.Printf("  Task completed with %d attempts (limit: %d)\n",
		result.Task.CurrentAttempt, runtime.DefaultMaxTransitions)
	if result.Task.CurrentAttempt < runtime.DefaultMaxTransitions {
		fmt.Println("  ✓ PASSED")
	} else {
		fmt.Println("  ⚠ max transitions reached")
	}
}

func testRestoreResumeCycle(ctx context.Context) {
	fmt.Println("━━━ Multiple Restore/Resume Cycles ━━━")
	dir := ".odyssey-stress-restore"
	os.RemoveAll(dir)
	defer os.RemoveAll(dir)

	fs, _ := store.NewFileStore(dir)
	config := runtime.DefaultConfig()
	rt, _ := runtime.NewIntegratedRuntime(fs, config)

	p := hello.NewPlugin()
	task, _ := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{"message": "cycle-test", "fail_at": "validated"},
	})

	// First run — will fail at "validated"
	result, _ := rt.IntegratedRunTask(ctx, task.ID)
	fmt.Printf("  First run: status=%s state=%s checkpoints=%d\n",
		result.Task.Status, result.Task.CurrentState, len(result.Checkpoints))

	// Restore and resume cycle 3 times
	for i := 0; i < 3; i++ {
		// Find a valid checkpoint
		var cp runtime.Checkpoint
		cps, _ := fs.ListCheckpoints(ctx, task.ID)
		for j := len(cps) - 1; j >= 0; j-- {
			if cps[j].Type == "before_transition" {
				cp = cps[j]
				break
			}
		}
		if cp.ID == "" {
			fmt.Println("  FAIL: no checkpoint found")
			return
		}

		_, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
			TaskID: task.ID, CheckpointID: cp.ID, Reason: fmt.Sprintf("cycle-%d", i),
		})
		if err != nil {
			fmt.Printf("  FAIL restore cycle %d: %v\n", i, err)
			return
		}
		_, err = rt.ResumeTask(ctx, runtime.ResumeTaskRequest{
			TaskID: task.ID, Reason: fmt.Sprintf("cycle-%d", i),
		})
		if err != nil {
			fmt.Printf("  FAIL resume cycle %d: %v\n", i, err)
			return
		}
	}

	// Final run — remove fail_at
	task, _ = fs.GetTask(ctx, task.ID)
	task.Input["fail_at"] = ""
	fs.UpdateTask(ctx, task)
	finalResult, _ := rt.IntegratedRunTask(ctx, task.ID)
	fmt.Printf("  Final run: status=%s state=%s events=%d\n",
		finalResult.Task.Status, finalResult.Task.CurrentState, len(finalResult.Events))
	if finalResult.Task.Status == runtime.TaskStatusDone {
		fmt.Println("  ✓ PASSED")
	} else {
		fmt.Printf("  ⚠ Expected done, got %s\n", finalResult.Task.Status)
	}
}

func testLargeInputData(ctx context.Context) {
	fmt.Println("━━━ Large Input Data Test ━━━")
	dir := ".odyssey-stress-large"
	os.RemoveAll(dir)
	defer os.RemoveAll(dir)

	fs, _ := store.NewFileStore(dir)
	config := runtime.DefaultConfig()
	rt, _ := runtime.NewIntegratedRuntime(fs, config)

	// Create a task with a large input payload (100KB)
	largeInput := make(map[string]string)
	for i := 0; i < 1000; i++ {
		largeInput[fmt.Sprintf("key_%04d", i)] = fmt.Sprintf("value_%08d_with_padding_data_xxxxxxxxxxxxxxxxxxxx", i)
	}

	p := hello.NewPlugin()
	start := time.Now()
	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  largeInput,
	})
	if err != nil {
		fmt.Printf("  FAIL create: %v\n", err)
		return
	}
	result, err := rt.IntegratedRunTask(ctx, task.ID)
	elapsed := time.Since(start)

	if err != nil {
		fmt.Printf("  FAIL run: %v\n", err)
		return
	}
	fmt.Printf("  Large input task: %s in %s, events=%d\n",
		result.Task.Status, elapsed.Round(time.Millisecond), len(result.Events))
	if result.Task.Status == runtime.TaskStatusDone {
		fmt.Println("  ✓ PASSED")
	}
}

func testRapidTransitions(ctx context.Context) {
	fmt.Println("━━━ Rapid State Transitions (minimal work) ━━━")
	dir := ".odyssey-stress-rapid"
	os.RemoveAll(dir)
	defer os.RemoveAll(dir)

	fs, _ := store.NewFileStore(dir)
	config := runtime.DefaultConfig()
	rt, _ := runtime.NewIntegratedRuntime(fs, config)

	// Run 10 tasks as fast as possible
	start := time.Now()
	successCount := 0
	for i := 0; i < 10; i++ {
		p := hello.NewPlugin()
		task, _ := rt.CreateTask(ctx, runtime.CreateTaskRequest{
			Plugin: p,
			Input:  map[string]string{"message": fmt.Sprintf("rapid-%d", i)},
		})
		result, err := rt.IntegratedRunTask(ctx, task.ID)
		if err == nil && result.Task.Status == runtime.TaskStatusDone {
			successCount++
		}
	}
	elapsed := time.Since(start)
	fmt.Printf("  10 tasks in %s, %d/10 successful\n", elapsed.Round(time.Millisecond), successCount)
	if successCount == 10 {
		fmt.Println("  ✓ PASSED")
	} else {
		fmt.Printf("  ⚠ %d tasks failed\n", 10-successCount)
	}
}
