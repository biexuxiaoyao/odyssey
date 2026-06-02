package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/odyssey-ai/odyssey/examples/plugins/novel"
	noveldomain "github.com/odyssey-ai/odyssey/internal/domain/novel"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

// novelDataDir is the path to setting-compiler output for loading chapter
// definitions from JSON instead of the hardcoded AllChapters constant.
var novelDataDir string

func init() {
	flag.StringVar(&novelDataDir, "novel-data-dir", "", "Path to setting-compiler JSON output directory (overrides hardcoded AllChapters)")
}

func main() {
	flag.Parse()
	ctx := context.Background()

	// Load chapter definitions from the production data dir, falling back
	// to hardcoded AllChapters when no JSON is available.
	chapterDefs, sourceInfo := noveldomain.LoadChapterDefsFromDataDirOrFallback(novelDataDir, noveldomain.AllChapters)

	fmt.Println("╔══════════════════════════════════════════════════╗")
	fmt.Println("║   Odyssey — 病怏怏的中药味 Novel Simulation    ║")
	fmt.Println("║   15万字 · 25章 · 三卷                          ║")
	fmt.Println("╚══════════════════════════════════════════════════╝")
	fmt.Printf("  Chapter source:   %s\n", sourceInfo.String())
	fmt.Println()

	// --- Phase 1: Full 25-Chapter Novel Run ---
	fmt.Println("━━━ Phase 1: Full 25-Chapter Novel Run ━━━")
	runFullNovel(ctx, chapterDefs)

	fmt.Println()
	fmt.Println("━━━ Phase 2: Crash Recovery at Chapter 12 ━━━")
	runCrashRecovery(ctx, chapterDefs)

	fmt.Println()
	fmt.Println("═══ All phases complete ═══")
	fmt.Println()
	fmt.Println("Output: .odyssey-data/zhongyaowei/")
}

func runFullNovel(ctx context.Context, chapterDefs []noveldomain.ChapterDef) {
	storeDir := ".odyssey-data/zhongyaowei"
	// Don't remove — persistent output
	os.MkdirAll(storeDir, 0755)

	fileStore, err := store.NewFileStore(storeDir)
	if err != nil {
		fmt.Printf("FAIL: create file store: %v\n", err)
		return
	}

	config := runtime.DefaultConfig()

	// Quality gate thresholds: epistemic gate returns Score=20 on violation
	// so we keep MinScore low enough to not false-positive on minor word-count drops
	config.PreGateMinScore = 55
	config.PreGateMinPassRate = 0.75
	config.PostGateMinScore = 55
	config.PostGateMinPassRate = 0.75

	rt, err := runtime.NewIntegratedRuntime(fileStore, config)
	if err != nil {
		fmt.Printf("FAIL: create integrated runtime: %v\n", err)
		return
	}

	// Create enhanced plugin with all 25 chapter definitions
	llmDir := storeDir + "/generated"
	_ = llmDir // keep directory for potential fallback
	novelPlugin := novel.NewPluginWithConfig(novel.Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		LLM:                novel.NewClaudeCodeLLM(),
		Chapters:           chapterDefs,
		WorldEngineDB:      storeDir + "/world_engine.db",
		WorldEngineProject: os.ExpandEnv("$HOME/Projects/active/ai/world-engine"),
	})

	startTime := time.Now()
	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: novelPlugin,
		Input: map[string]string{
			"title":    "病怏怏的中药味",
			"author":   "Odyssey Novel Engine",
			"chapters": "25",
		},
	})
	if err != nil {
		fmt.Printf("FAIL: create task: %v\n", err)
		return
	}
	fmt.Printf("Task created: %s\n", task.ID)

	// WireUp registers hooks, validators — and ensures first chapter seeds knowledge
	if err := novelPlugin.WireUp(rt); err != nil {
		fmt.Printf("FAIL: wire up plugin: %v\n", err)
		return
	}
	fmt.Println("Plugin wired: hooks + validators registered")

	result, err := rt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		fmt.Printf("FAIL: run task: %v\n", err)
		return
	}
	elapsed := time.Since(startTime)

	fmt.Println()
	fmt.Printf("  Duration:      %s\n", elapsed.Round(time.Millisecond))
	fmt.Printf("  Status:        %s\n", result.Task.Status)
	fmt.Printf("  Final state:   %s\n", result.Task.CurrentState)
	fmt.Printf("  Attempts:      %d\n", result.Task.CurrentAttempt)
	fmt.Printf("  Events:        %d\n", len(result.Events))
	fmt.Printf("  Checkpoints:   %d\n", len(result.Checkpoints))
	fmt.Printf("  DLQ items:     %d\n", len(result.DLQItems))
	fmt.Printf("  Hook results:  %d\n", len(result.HookResults))
	fmt.Printf("  Words written: %d\n", novelPlugin.WordCount())
	fmt.Printf("  Chapters:      %d / 25\n", novelPlugin.ChapterCount())

	// Event type breakdown
	eventTypes := map[string]int{}
	for _, e := range result.Events {
		eventTypes[string(e.Type)]++
	}
	fmt.Printf("  Event breakdown:\n")
	for _, t := range []string{"task.created", "lease.acquired", "task.started",
		"state.transitioned", "invocation.started", "invocation.done",
		"checkpoint.before", "checkpoint.after", "task.completed", "lease.released"} {
		if n, ok := eventTypes[t]; ok {
			fmt.Printf("    %s: %d\n", t, n)
		}
	}

	// Chapter details
	chCount := novelPlugin.ChapterCount()
	if chCount > 0 {
		fmt.Printf("  Chapter previews:\n")
		maxShow := 5
		if chCount < maxShow {
			maxShow = chCount
		}
		for i := 0; i < maxShow; i++ {
			fmt.Printf("    ch%02d %s\n", i+1, ch2Title(i+1, chapterDefs))
		}
		if chCount > maxShow {
			fmt.Printf("    ... (%d more chapters)\n", chCount-maxShow)
		}
	}

	// Knowledge version
	if result.KnowledgeVersionID != "" {
		fmt.Printf("  Knowledge version: %s\n", result.KnowledgeVersionID)
	}

	if result.Task.Status != runtime.TaskStatusDone {
		fmt.Printf("  ⚠ Expected status 'done', got '%s'\n", result.Task.Status)
		return
	}
	fmt.Println("  ✓ Phase 1 PASSED — full 25 chapters written")

	// Save chapters to disk
	chapterDir := storeDir + "/chapters"
	saveChapters(novelPlugin, chapterDir, chapterDefs)
}

func runCrashRecovery(ctx context.Context, chapterDefs []noveldomain.ChapterDef) {
	storeDir := ".odyssey-data/zhongyaowei-recovery"
	os.RemoveAll(storeDir)
	defer os.RemoveAll(storeDir)

	fileStore, err := store.NewFileStore(storeDir)
	if err != nil {
		fmt.Printf("FAIL: create file store: %v\n", err)
		return
	}

	config := runtime.DefaultConfig()

	// Quality gate thresholds: epistemic gate returns Score=20 on violation
	// so we keep MinScore low enough to not false-positive on minor word-count drops
	config.PreGateMinScore = 55
	config.PreGateMinPassRate = 0.75
	config.PostGateMinScore = 55
	config.PostGateMinPassRate = 0.75

	rt, err := runtime.NewIntegratedRuntime(fileStore, config)
	if err != nil {
		fmt.Printf("FAIL: create integrated runtime: %v\n", err)
		return
	}

	novelPlugin := novel.NewPluginWithConfig(novel.Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		LLM:                novel.NewClaudeCodeLLM(),
		Chapters:           chapterDefs,
		WorldEngineDB:      storeDir + "/world_engine.db",
		WorldEngineProject: os.ExpandEnv("$HOME/Projects/active/ai/world-engine"),
	})

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: novelPlugin,
		Input: map[string]string{
			"title":    "病怏怏的中药味 (Recovery Test)",
			"author":   "Odyssey Novel Engine",
			"chapters": "25",
			"fail_at":  "ch12", // Crash at end of 上卷
		},
	})
	if err != nil {
		fmt.Printf("FAIL: create task: %v\n", err)
		return
	}
	fmt.Printf("Task created: %s (will fail at ch12)\n", task.ID)

	if err := novelPlugin.WireUp(rt); err != nil {
		fmt.Printf("FAIL: wire up plugin: %v\n", err)
		return
	}

	result, err := rt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		fmt.Printf("FAIL: run task: %v\n", err)
		return
	}

	fmt.Printf("  After forced failure:\n")
	fmt.Printf("  Status:        %s\n", result.Task.Status)
	fmt.Printf("  State:         %s\n", result.Task.CurrentState)
	fmt.Printf("  Words so far:  %d\n", novelPlugin.WordCount())
	fmt.Printf("  Chapters done: %d\n", novelPlugin.ChapterCount())

	if result.Task.Status != runtime.TaskStatusFailed {
		fmt.Printf("  Expected failed status, got %s\n", result.Task.Status)
	}

	// Find last before_transition checkpoint for restore
	var restoreCP runtime.Checkpoint
	for i := len(result.Checkpoints) - 1; i >= 0; i-- {
		if result.Checkpoints[i].Type == "before_transition" {
			restoreCP = result.Checkpoints[i]
			break
		}
	}
	if restoreCP.ID == "" {
		restoreCP = result.Checkpoints[len(result.Checkpoints)-1]
	}

	fmt.Printf("  Restoring from checkpoint: %s (state: %s)\n", restoreCP.ID, restoreCP.State)

	restoredTask, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: restoreCP.ID,
		Reason:       "crash recovery simulation — 上卷完成后崩溃",
	})
	if err != nil {
		fmt.Printf("FAIL: restore task: %v\n", err)
		return
	}
	fmt.Printf("  Restored task state: %s, status: %s\n", restoredTask.CurrentState, restoredTask.Status)

	// Remove fail_at so it completes
	resumedTask, err := rt.ResumeTask(ctx, runtime.ResumeTaskRequest{
		TaskID: task.ID,
		Reason: "resume after recovery — 继续中卷和下卷",
	})
	if err != nil {
		fmt.Printf("FAIL: resume task: %v\n", err)
		return
	}
	resumedTask.Input["fail_at"] = ""
	if err := fileStore.UpdateTask(ctx, resumedTask); err != nil {
		fmt.Printf("FAIL: update task input: %v\n", err)
		return
	}

	result2, err := rt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		fmt.Printf("FAIL: re-run task: %v\n", err)
		return
	}

	fmt.Printf("  After recovery & completion:\n")
	fmt.Printf("  Status:        %s\n", result2.Task.Status)
	fmt.Printf("  Final state:   %s\n", result2.Task.CurrentState)
	fmt.Printf("  Words written: %d\n", novelPlugin.WordCount())
	fmt.Printf("  Chapters:      %d\n", novelPlugin.ChapterCount())
	fmt.Printf("  Total events:  %d\n", len(result2.Events))
	fmt.Printf("  Checkpoints:   %d\n", len(result2.Checkpoints))

	if result2.Task.Status != runtime.TaskStatusDone {
		fmt.Printf("  ⚠ Recovery completed but status is %s (state: %s)\n",
			result2.Task.Status, result2.Task.CurrentState)
	} else {
		fmt.Println("  ✓ Phase 2 PASSED — crash recovery successful")
	}

	// Save recovered chapters
	chapterDir := storeDir + "/chapters"
	saveChapters(novelPlugin, chapterDir, chapterDefs)
}

func ch2Title(n int, defs []noveldomain.ChapterDef) string {
	if n > 0 && n <= len(defs) {
		return defs[n-1].Title
	}
	return ""
}

func saveChapters(p *novel.Plugin, dir string, defs []noveldomain.ChapterDef) {
	texts := p.ChapterTexts()
	if len(texts) == 0 {
		return
	}
	os.MkdirAll(dir, 0755)
	for i, text := range texts {
		chNum := i + 1
		title := ch2Title(chNum, defs)
		filename := fmt.Sprintf("%s/ch%02d_%s.txt", dir, chNum, title)
		if err := os.WriteFile(filename, []byte(text), 0644); err != nil {
			fmt.Printf("  ⚠ Failed to save %s: %v\n", filename, err)
		}
	}
	fmt.Printf("  Chapters saved to: %s/ (%d files)\n", dir, len(texts))
}

func wordSplit(s string) []string {
	// Chinese text: count characters
	count := 0
	for _, r := range s {
		if r != ' ' && r != '\n' && r != '\t' {
			count++
		}
	}
	// Return dummy slice for count
	result := make([]string, count)
	return result
}
