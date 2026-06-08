// odyssey-novel-e2e — 验证 Tick-lite 集成的小说生成管线
//
// 用法：
//
//	go run ./cmd/odyssey-novel-e2e \
//	  --we-project /path/to/world-engine \
//	  --we-db /path/to/world.db \
//	  --compiled-dir /path/to/compiled
//
// 前置条件：
//   - world.db 已通过 tick_lite_query.py init 初始化
//   - compiled-dir 包含 chapters.json 和 character_seed.json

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

func main() {
	weProject := flag.String("we-project", "", "world-engine project root")
	weDB := flag.String("we-db", "", "path to world-engine SQLite DB")
	compiledDir := flag.String("compiled-dir", "", "path to compiled novel data")
	chapters := flag.Int("chapters", 3, "number of chapters to generate")
	startChapter := flag.Int("start-chapter", 0, "start from chapter N")
	flag.Parse()

	if *weProject == "" || *weDB == "" || *compiledDir == "" {
		fmt.Fprintf(os.Stderr, "Usage: odyssey-novel-e2e --we-project ... --we-db ... --compiled-dir ...\n")
		os.Exit(1)
	}

	ctx := context.Background()

	// ── Store + Runtime ──
	s := store.NewMemoryStore()
	config := runtime.DefaultConfig()
	config.EnableQualityGate = false
	config.EnableSideEffects = false
	config.LeaseTTL = 300 * time.Second

	rt, err := runtime.NewIntegratedRuntime(s, config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: runtime: %v\n", err)
		os.Exit(1)
	}

	// ── MockLLM (no real API calls) ──
	llm := noveldomain.NewMockLLM()

	// ── Chapter definitions ──
	chapterDefs, _ := noveldomain.LoadChapterDefsFromDataDirOrFallback(*compiledDir, noveldomain.AllChapters)
	if *startChapter > 0 {
		startIdx := *startChapter - 1
		endIdx := startIdx + *chapters
		if endIdx > len(chapterDefs) { endIdx = len(chapterDefs) }
		chapterDefs = chapterDefs[startIdx:endIdx]
	} else if *chapters > 0 && *chapters < len(chapterDefs) {
		chapterDefs = chapterDefs[:*chapters]
	}
	fmt.Printf("Chapters: %d (from %s)\n", len(chapterDefs), *compiledDir)

	// ── Plugin with tick-lite adapter ──
	novelPlugin := novel.NewPluginWithConfig(noveldomain.Config{
		ChapterCount:       len(chapterDefs),
		StartChapter:      *startChapter,
		FullChapterCount:   len(chapterDefs),
		WordsPerBatch:      200,
		Enhanced:           true,
		LLM:                llm,
		Chapters:           chapterDefs,
		WorldEngineDB:      *weDB,
		WorldEngineProject: *weProject,
		WorldEngineMode:    "tick-lite",
		NovelDataDir:       *compiledDir,
		StrictWorldTruth:   true,
	})

	// ── Create task ──
	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: novelPlugin,
		Input:  map[string]string{"title": "tick-lite e2e"},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: create task: %v\n", err)
		os.Exit(1)
	}

	// ── Wire up (this triggers WE Initialize via enterChapterHook) ──
	if err := novelPlugin.WireUp(rt); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: wire up: %v\n", err)
		os.Exit(1)
	}

	// ── Run ──
	result, runErr := rt.IntegratedRunTask(ctx, task.ID)

	if runErr != nil {
		fmt.Fprintf(os.Stderr, "FAIL: run task: %v\n", runErr)
		os.Exit(1)
	}
	if result == nil || result.Task.Status != "done" {
		fmt.Fprintf(os.Stderr, "FAIL: task not done (status=%s)\n", result.Task.Status)
		os.Exit(1)
	}

	texts := novelPlugin.ChapterTexts()
	fmt.Printf("Generation: %d chapters, %d total words\n", len(texts), novelPlugin.WordCount())
	for i, text := range texts {
		fmt.Printf("  ch%02d: %d bytes\n", i+1, len(text))
	}

	fmt.Println("PASS: tick-lite e2e integration verified")
}
