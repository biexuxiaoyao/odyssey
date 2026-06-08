// Odyssey Novel Generate — formal 25-chapter novel generation CLI.
//
// Usage:
//
//	go run ./cmd/odyssey-novel-generate
//	go run ./cmd/odyssey-novel-generate -title "病怏怏的中药味" -chapters 25
//
// When --novel-data-dir is not set, the CLI auto-detects compiler output at:
//  1. ../setting-compiler/output/<title>/
//  2. <output-dir>/compiled/
//
// Chapter definitions are loaded via LoadChapterDefsFromDataDirOrFallback:
// the helper tries packs/novel/chapters.json first, then legacy
// chapters.json, and only falls back to the hardcoded AllChapters
// constant when no JSON data is available.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/odyssey-ai/odyssey/examples/plugins/novel"
	noveldomain "github.com/odyssey-ai/odyssey/internal/domain/novel"
	"github.com/odyssey-ai/odyssey/internal/quality"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

func main() {
	var (
		outputDir          = flag.String("output-dir", ".odyssey-data/zhongyaowei", "output directory")
		title              = flag.String("title", "病怏怏的中药味", "novel title")
		author             = flag.String("author", "Odyssey Novel Engine", "author name")
		chapters           = flag.Int("chapters", 25, "number of chapters")
		worldEngineProject = flag.String("world-engine-project", os.ExpandEnv("$HOME/Projects/active/ai/world-engine"), "path to world-engine project root")
		worldEngineDB      = flag.String("world-engine-db", "", "path to world-engine SQLite DB")
		worldEngineMode    = flag.String("world-engine-mode", "", "WE mode (empty=V1/V2, tick-lite=EventLog only)")
		startChapter      = flag.Int("start-chapter", 0, "start from chapter N (0 or 1 = first chapter)")
		llmBackend         = flag.String("llm", "api", "LLM backend: api, claude, file")
		novelDataDirFlag   = flag.String("novel-data-dir", "", "compiler output (auto-detected if empty)")
		proseDirFlag       = flag.String("prose-dir", "", "chapter .txt files (default: <output-dir>/chapters)")
	)
	flag.Parse()

	ctx := context.Background()

	if *chapters <= 0 {
		fmt.Fprintf(os.Stderr, "chapters must be >= 1 (got %d)\n", *chapters)
		os.Exit(1)
	}

	// ── Resolve defaults ──
	weDB := *worldEngineDB
	if weDB == "" {
		weDB = *outputDir + "/world_engine.db"
	}

	// Auto-detect novel data dir
	novelDataDir := *novelDataDirFlag
	if novelDataDir == "" {
		candidates := []string{
			filepath.Join("..", "novel-framework", "instances", "zhongyaowei", "compiled"),
			filepath.Join("..", "setting-compiler", "output", "zhongyaowei"),
			filepath.Join(*outputDir, "compiled"),
		}
		for _, c := range candidates {
			chPath := filepath.Join(c, "chapters.json")
			seedPath := filepath.Join(c, "character_seed.json")
			if info, err := os.Stat(chPath); err == nil && !info.IsDir() && info.Size() > 0 {
				if info2, err2 := os.Stat(seedPath); err2 == nil && !info2.IsDir() && info2.Size() > 0 {
					novelDataDir = c
					break
				}
			}
		}
	}

	// Auto-detect prose dir
	proseDir := *proseDirFlag
	if proseDir == "" {
		proseDir = *outputDir + "/chapters"
	}

	fmt.Println("╔══════════════════════════════════════════════════╗")
	fmt.Println("║   Odyssey Novel Generate                       ║")
	fmt.Printf("║   《%s》%d章                        ║\n", *title, *chapters)
	fmt.Println("╚══════════════════════════════════════════════════╝")
	fmt.Printf("  Output dir:       %s\n", *outputDir)
	fmt.Printf("  LLM backend:      %s\n", *llmBackend)
	fmt.Printf("  World Engine DB:  %s\n", weDB)
	if novelDataDir != "" {
		fmt.Printf("  Novel data dir:   %s\n", novelDataDir)
	}
	fmt.Printf("  Prose dir:        %s\n", proseDir)
	fmt.Println()

	// ── LLM backend ──
	var llm noveldomain.LLM
	switch *llmBackend {
	case "claude":
		llm = novel.NewClaudeCodeLLM()
		fmt.Println("  Using Claude Code CLI backend")
	case "api":
		llm = noveldomain.NewAPILLM()
		fmt.Println("  Using DeepSeek API backend")
	case "file":
		llm = noveldomain.NewFileLLM(*outputDir + "/chapters")
		fmt.Println("  Using FileLLM (reads existing chapters)")
	default:
		fmt.Fprintf(os.Stderr, "unknown LLM backend: %q (valid: api, claude, file)\n", *llmBackend)
		os.Exit(1)
	}

	// ── Store ──
	os.MkdirAll(*outputDir, 0755)
	fileStore, err := store.NewFileStore(*outputDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: create file store: %v\n", err)
		os.Exit(1)
	}

	// ── Runtime ──
	config := runtime.DefaultConfig()
	// EnableQualityGate: runtime 对注册 validator 做最终裁决，阻止 blocking 级落盘
	config.EnableQualityGate = true
	config.PreGateMinScore = 55
	config.PreGateMinPassRate = 0.75
	config.LeaseTTL = 7200 * time.Second

	rt, err := runtime.NewIntegratedRuntime(fileStore, config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: create integrated runtime: %v\n", err)
		os.Exit(1)
	}

	// ── Novel Plugin ──
	// Load chapter definitions via the canonical helper. It tries
	// packs/novel/chapters.json first, then legacy flat chapters.json,
	// and falls back to hardcoded AllChapters only as last resort.
	chapterDefs, sourceInfo := noveldomain.LoadChapterDefsFromDataDirOrFallback(novelDataDir, noveldomain.AllChapters)
	fullChapterCount := len(chapterDefs)
	if *startChapter > 0 {
		startIdx := *startChapter - 1
		endIdx := startIdx + *chapters
		if endIdx > len(chapterDefs) { endIdx = len(chapterDefs) }
		chapterDefs = chapterDefs[startIdx:endIdx]
	} else if *chapters > 0 && *chapters < len(chapterDefs) {


	if *chapters > 0 && *chapters < len(chapterDefs) {
		chapterDefs = chapterDefs[:*chapters]
	}
	}
	fmt.Printf("  Chapter source:   %s\n", sourceInfo.String())

	novelPlugin := novel.NewPluginWithConfig(novel.Config{
		ChapterCount:       *chapters,
		StartChapter:      *startChapter,
		FullChapterCount:   fullChapterCount,
		WordsPerBatch:      10000,
		Enhanced:           true,
		LLM:                llm,
		Chapters:           chapterDefs,
		WorldEngineDB:      weDB,
		WorldEngineProject: *worldEngineProject,
		NovelDataDir:       novelDataDir,
  WorldEngineMode:    *worldEngineMode,
		ProseDir:           proseDir,
	})

	// ── Create task ──
	startTime := time.Now()
	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: novelPlugin,
		Input: map[string]string{
			"title":    *title,
			"author":   *author,
			"chapters": fmt.Sprintf("%d", *chapters),
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: create task: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("  Task created: %s\n", task.ID)

	// ── WireUp ──
	if err := novelPlugin.WireUp(rt); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: wire up plugin: %v\n", err)
		os.Exit(1)
	}
	customizeNovelGenerateQualityGates(rt, config)
	fmt.Println("  Plugin wired: hooks + validators registered")

	// ── Run ──
	result, runErr := rt.IntegratedRunTask(ctx, task.ID)
	elapsed := time.Since(startTime)

	// ── Report ──
	fmt.Println()
	fmt.Println("━━━ Generation Complete ━━━")
	fmt.Printf("  Duration:      %s\n", elapsed.Round(time.Millisecond))
	if runErr != nil {
		fmt.Fprintf(os.Stderr, "  ⚠ Run error: %v\n", runErr)
	}
	if result != nil {
		fmt.Printf("  Status:        %s\n", result.Task.Status)
		fmt.Printf("  Final state:   %s\n", result.Task.CurrentState)
		fmt.Printf("  Attempts:      %d\n", result.Task.CurrentAttempt)
		fmt.Printf("  Events:        %d\n", len(result.Events))
		fmt.Printf("  Checkpoints:   %d\n", len(result.Checkpoints))
		fmt.Printf("  DLQ items:     %d\n", len(result.DLQItems))
		fmt.Printf("  Hook results:  %d\n", len(result.HookResults))
	}
	fmt.Printf("  Words written: %d\n", novelPlugin.WordCount())
	fmt.Printf("  Chapters:      %d / %d\n", novelPlugin.ChapterCount(), *chapters)

	// ── Save chapters ──
	chapterDir := *outputDir + "/chapters"
	saveChapters(novelPlugin, chapterDir, chapterDefs, task.ID, *llmBackend)
	// Write provenance metadata alongside chapter files
	// Write aggregated provenance summary
	noveldomain.WriteChapterProvenanceSummary(chapterDir, task.ID, *llmBackend)

	if runErr != nil {
		os.Exit(1)
	}
	if result == nil || result.Task.Status != runtime.TaskStatusDone {
		fmt.Printf("  ⚠ Task status: %s\n", "incomplete")
		os.Exit(1)
	}
	fmt.Println("  ✓ Generation completed successfully")
}

func customizeNovelGenerateQualityGates(rt *runtime.IntegratedRuntime, config *runtime.Config) {
	qrt := rt.QualityRuntime()
	if qrt == nil {
		return
	}

	// Formal novel generation validates chapter output after generation inside the
	// plugin and again at runtime post-gate. The pre-transition gate evaluates the
	// next chapter before any text exists, so it must be a no-op here.
	if gate, ok := qrt.GetGate(config.PreTransitionGate); ok {
		gate.Validators = nil
		gate.Thresholds.MinScore = 0
		gate.Thresholds.MinPassRate = 0
		gate.Thresholds.CriticalFailureAllowed = true
		_ = qrt.UpsertGate(gate)
	}

	// For unattended novel generation, Warn-level post-gate findings should not
	// pause the task, and Error-level retries are already handled by the plugin's
	// own rewrite loop. Runtime post-gate remains the final critical fail-closed.
	if gate, ok := qrt.GetGate(config.PostTransitionGate); ok {
		gate.Thresholds.MinPassRate = 0
		var actions []quality.FailureAction
		for _, action := range gate.FailureActions {
			if action.OnSeverity == quality.SeverityWarn && action.Action == quality.ActionManualReview {
				continue
			}
			if action.OnSeverity == quality.SeverityError && action.Action == quality.ActionRetry {
				continue
			}
			actions = append(actions, action)
		}
		gate.FailureActions = actions
		_ = qrt.UpsertGate(gate)
	}
}

func saveChapters(p *novel.Plugin, dir string, defs []noveldomain.ChapterDef, taskID string, llmBackend string) {
	texts := p.ChapterTexts()
	if len(texts) == 0 {
		return
	}
	os.MkdirAll(dir, 0755)
	saved := 0
	for i, text := range texts {
		chNum := i + 1
		title := ""
		if chNum <= len(defs) {
			title = defs[chNum-1].Title
		}
		if err := noveldomain.WriteChapterWithMeta(dir, chNum, title, text, noveldomain.SourceRuntimeGenerate, taskID, llmBackend, 0); err != nil {
			fmt.Printf("  ⚠ Failed to save ch%02d: %v\n", chNum, err)
		}
		saved++
		if title != "" {
			namedPath := fmt.Sprintf("%s/ch%02d_%s.txt", dir, chNum, title)
			if err := os.WriteFile(namedPath, []byte(text), 0644); err != nil {
				fmt.Printf("  ⚠ Failed to save %s: %v\n", namedPath, err)
			}
			saved++
		}
	}
	fmt.Printf("  Chapters saved to: %s/ (%d files)\n", dir, saved)
}
