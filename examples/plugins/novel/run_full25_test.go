package novel

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"
)

func TestRunFull25RealLLM(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full 25-chapter real LLM run in short mode")
	}

	// ── API key ──
	keyOut, err := exec.Command("security", "find-generic-password", "-s", "deepseek", "-w").Output()
	if err != nil {
		t.Skip("no API key in keychain")
	}
	os.Setenv("DEEPSEEK_API_KEY", strings.TrimSpace(string(keyOut)))

	// ── World Engine project ──
	_, file, _, _ := goruntime.Caller(0)
	project := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "world-engine"))
	if _, err := os.Stat(filepath.Join(project, "scripts", "init_zhongyaowei.py")); err != nil {
		t.Skipf("world-engine not found at %s", project)
	}

	// ── Seed temp DB ──
	dbPath := filepath.Join(t.TempDir(), "zhongyaowei.db")
	seedCmd := exec.Command("uv", "run", "python",
		filepath.Join(project, "scripts", "init_zhongyaowei.py"),
		"--db", dbPath,
	)
	seedCmd.Dir = project
	seedCmd.Env = append(os.Environ(), "UV_CACHE_DIR="+filepath.Join(project, ".cache", "uv"))
	if out, err := seedCmd.CombinedOutput(); err != nil {
		t.Fatalf("seed: %v\n%s", err, string(out))
	}

	// ── Output dir ──
	outDir := "/tmp/odyssey_full25"
	os.MkdirAll(outDir, 0755)

	// ── Plugin ──
	llm := NewAPILLM()
	p := NewPluginWithConfig(Config{
		Enhanced:           true,
		Chapters:           AllChapters,
		WorldEngineDB:      dbPath,
		WorldEngineProject: project,
		LLM:                llm,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3600*time.Second)
	defer cancel()

	result, err := p.ensureWorldEngineInitialized(ctx)
	if err != nil || result == nil || !result.OK {
		t.Fatalf("WE init: %v / %#v", err, result)
	}
	t.Logf("WE ready: %d events", result.EventCount)

	// ── Generate ──
	totalWords := 0
	chapterStats := make([]int, 26)
	chapterTitles := make(map[int]string)
	for _, c := range AllChapters {
		chapterTitles[c.Number] = c.Title
	}

	for ch := 1; ch <= 25; ch++ {
		t.Logf("=== ch%02d %s ===", ch, chapterTitles[ch])

		pkg := p.buildChapterRenderPackage(ch, "")
		basePrompt := pkg.Prompt()
		cogCtx := p.getCognitiveContext(ctx, ch)
		if cogCtx != "" {
			basePrompt += "\n\n=== 认知约束 ===\n" + cogCtx
		}

		// ── 分段生成逻辑 ──
		wordTarget := pkg.Contract.WordTarget
		segments := SegmentCount(wordTarget)
		wordsPerSeg := WordsPerSegment(wordTarget, segments)

		var text string
		var err error
		start := time.Now()

		if segments <= 1 {
			// 单段生成
			chCtx, chCancel := context.WithTimeout(ctx, 120*time.Second)
			text, err = llm.Generate(chCtx, basePrompt)
			chCancel()
		} else {
			// 分段生成：逐段调 LLM 后合并
			t.Logf("  📦 分段生成 — %d字目标，拆为%d段", wordTarget, segments)
			var sb strings.Builder
			for seg := 1; seg <= segments; seg++ {
				segPrompt := pkg.BuildSegmentPrompt(basePrompt, seg, segments, wordsPerSeg[seg-1])

				segCtx, segCancel := context.WithTimeout(ctx, 120*time.Second)
				segText, segErr := llm.Generate(segCtx, segPrompt)
				segCancel()

				if segErr != nil {
					err = segErr
					break
				}

				sb.WriteString(segText)
				if seg < segments {
					sb.WriteString("\n\n")
				}

				segWords := len([]rune(strings.ReplaceAll(segText, " ", "")))
				t.Logf("  ✅ ch%02d 第%d/%d段: %d字", ch, seg, segments, segWords)
			}
			if err == nil {
				text = sb.String()
			}
		}

		elapsed := time.Since(start).Round(time.Second)

		if err != nil {
			t.Logf("  ⚠ FAILED: %v", err)
			chapterStats[ch] = -1
			continue
		}

		words := len([]rune(strings.ReplaceAll(text, " ", "")))
		totalWords += words
		chapterStats[ch] = words

		outPath := filepath.Join(outDir, fmt.Sprintf("ch%02d.txt", ch))
		os.WriteFile(outPath, []byte(text), 0644)
		t.Logf("  ✅ %d 字 (%v)", words, elapsed)
	}

	// ── Final report ──
	t.Log("\n========== 25章生成报告 ==========")
	for ch := 1; ch <= 25; ch++ {
		w := chapterStats[ch]
		title := chapterTitles[ch]
		if w < 0 {
			t.Logf("  ch%02d %-16s ❌ FAILED", ch, title)
		} else {
			t.Logf("  ch%02d %-16s %5d 字", ch, title, w)
		}
	}
	t.Logf("  总字数: %d 字", totalWords)
	t.Logf("  输出目录: %s/", outDir)
}
