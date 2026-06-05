package noveldomain

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type strictSampleArtifact struct {
	Chapter          int
	Title            string
	Prompt           string
	SampleText       string
	WordTruthSource  string
	ChapterSource    string
	HasProseStyle    bool
	HasPromiseHints  bool
	HasQualityBridge bool
	HasDramaticIrony bool
}

func buildStrictSampleArtifact(t *testing.T, chapter int) strictSampleArtifact {
	t.Helper()

	compiledDir := realZhongyaoweiCompiledDir(t)
	chapters, sourceInfo := LoadChapterDefsFromDataDirOrFallback(compiledDir, AllChapters)
	if sourceInfo.Source != "v2_packs_novel" {
		t.Fatalf("expected compiled chapters from v2 packs/novel, got %s", sourceInfo.String())
	}

	project, dbPath := testRealWorldEngineDB(t)
	ctx := context.Background()

	p := NewPluginWithConfig(Config{
		Enhanced:           true,
		Chapters:           chapters,
		NovelDataDir:       compiledDir,
		StrictWorldTruth:   true,
		WorldEngineDB:      dbPath,
		WorldEngineProject: project,
		LLM:                NewMockLLM(),
		MaxReDriveRounds:   0,
	})

	initResult, err := p.weProvider.Initialize(ctx)
	if err != nil {
		t.Fatalf("initialize world engine: %v", err)
	}
	if initResult == nil || !initResult.OK {
		t.Fatalf("world engine not ready: %#v", initResult)
	}

	pkg, err := p.buildChapterRenderPackageWithError(ctx, chapter, "")
	if err != nil {
		t.Skipf("real WE strict sample path not ready for ch%02d: %v", chapter, err)
	}

	p.renderPackage = &pkg
	p.chapterNum = chapter

	prompt := pkg.Prompt()
	text, err := p.llm.Generate(ctx, prompt)
	if err != nil {
		t.Fatalf("mock generation ch%02d: %v", chapter, err)
	}

	return strictSampleArtifact{
		Chapter:          chapter,
		Title:            pkg.Chapter.Title,
		Prompt:           prompt,
		SampleText:       text,
		WordTruthSource:  pkg.Snapshot.WorldTruthSource,
		ChapterSource:    sourceInfo.Source,
		HasProseStyle:    strings.Contains(prompt, "=== 文体规则（全局） ==="),
		HasPromiseHints:  strings.Contains(prompt, "=== 承诺/力场提示 ==="),
		HasQualityBridge: strings.Contains(prompt, "=== 质量契约关联 ==="),
		HasDramaticIrony: strings.Contains(prompt, "=== 戏剧性反讽"),
	}
}

func assertSampleExcludesAll(t *testing.T, chapter int, text string, excludes []string) {
	t.Helper()
	for _, s := range excludes {
		if strings.Contains(text, s) {
			t.Fatalf("ch%02d sample should not contain %q\ntext:\n%s", chapter, s, text)
		}
	}
}

func assertSampleIncludesAny(t *testing.T, chapter int, text string, options []string) {
	t.Helper()
	for _, s := range options {
		if strings.Contains(text, s) {
			return
		}
	}
	t.Fatalf("ch%02d sample missing all expected markers %v\ntext:\n%s", chapter, options, text)
}

func TestStrictSampleGeneration_KeyChaptersDryRun(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "strict-samples")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	artifacts := map[int]strictSampleArtifact{}
	for _, ch := range []int{1, 6, 8, 23} {
		artifacts[ch] = buildStrictSampleArtifact(t, ch)
	}

	for _, ch := range []int{1, 6, 8, 23} {
		a := artifacts[ch]
		if a.WordTruthSource != "we_snapshot" {
			t.Fatalf("ch%02d world truth source=%q, want we_snapshot", ch, a.WordTruthSource)
		}
		if a.ChapterSource != "v2_packs_novel" {
			t.Fatalf("ch%02d chapter source=%q, want v2_packs_novel", ch, a.ChapterSource)
		}
		if strings.Contains(a.Prompt, "legacy_fallback") {
			t.Fatalf("ch%02d prompt should not contain legacy_fallback", ch)
		}
		if a.HasDramaticIrony {
			t.Fatalf("ch%02d strict prompt should not contain local DramaticIrony", ch)
		}
		if err := os.WriteFile(filepath.Join(outDir, fmt.Sprintf("ch%02d.txt", ch)), []byte(a.SampleText), 0o644); err != nil {
			t.Fatalf("write sample ch%02d: %v", ch, err)
		}
	}

	ch1 := artifacts[1]
	if !ch1.HasProseStyle || !ch1.HasPromiseHints || !ch1.HasQualityBridge {
		t.Fatal("ch01 prompt should contain prose style, promise hints, and quality bridge sections")
	}
	assertSampleIncludesAny(t, 1, ch1.SampleText, []string{
		"保温杯",
		"药味",
		"粉笔灰",
		"冷白",
	})
	assertSampleExcludesAll(t, 1, ch1.SampleText, []string{
		"命运",
		"预示",
		"主题是",
	})

	ch6 := artifacts[6]
	assertSampleIncludesAny(t, 6, ch6.Prompt, []string{
		"背面极短闪现：背面也有字，密密的，像药方",
	})
	assertSampleExcludesAll(t, 6, ch6.SampleText, []string{
		"去苦参",
		"加麦冬",
		"温补",
		"药方理解",
		"每一味药都少了一克",
	})
	assertSampleExcludesAll(t, 6, ch6.SampleText, []string{
		"药名",
	})

	ch8 := artifacts[8]
	assertSampleIncludesAny(t, 8, ch8.Prompt, []string{
		"我跑完了",
		"听到了",
		"关窗",
		"咔哒",
	})
	assertSampleExcludesAll(t, 8, ch8.SampleText, []string{
		"她没有药味了，他也就没有理由了",
		"江辞是因为",
		"隔着好几米闻到",
	})
	assertSampleIncludesAny(t, 8, ch8.Prompt, []string{
		"不得解释江辞动机",
		"禁止写隔着好几米闻到她身上的药味",
	})

	ch23 := artifacts[23]
	assertSampleIncludesAny(t, 23, ch23.Prompt, []string{
		"她看懂了。太晚了。",
		"药方——手写的，他的字",
	})
	assertSampleExcludesAll(t, 23, ch23.SampleText, []string{
		"说明一下",
		"总结来说",
		"这说明",
	})

	for _, ch := range []int{1, 6, 8, 23} {
		a := artifacts[ch]
		t.Logf("✅ strict sample ch%02d %s: source=%s chapter_source=%s prose=%v promise=%v quality=%v dramatic_irony=%v out=%s",
			ch,
			a.Title,
			a.WordTruthSource,
			a.ChapterSource,
			a.HasProseStyle,
			a.HasPromiseHints,
			a.HasQualityBridge,
			a.HasDramaticIrony,
			filepath.Join(outDir, fmt.Sprintf("ch%02d.txt", ch)),
		)
	}
}

func TestStrictSampleGeneration_RealWEReadyEvidence(t *testing.T) {
	project, dbPath := testRealWorldEngineDB(t)
	compiledDir := realZhongyaoweiCompiledDir(t)
	chapters, sourceInfo := LoadChapterDefsFromDataDirOrFallback(compiledDir, AllChapters)
	if sourceInfo.Source != "v2_packs_novel" {
		t.Fatalf("expected compiled chapters from v2 packs/novel, got %s", sourceInfo.String())
	}

	p := NewPluginWithConfig(Config{
		Enhanced:           true,
		Chapters:           chapters,
		NovelDataDir:       compiledDir,
		StrictWorldTruth:   true,
		WorldEngineDB:      dbPath,
		WorldEngineProject: project,
		LLM:                NewMockLLM(),
		MaxReDriveRounds:   0,
	})

	ctx := context.Background()
	initResult, err := p.weProvider.Initialize(ctx)
	if err != nil {
		t.Fatalf("initialize world engine: %v", err)
	}
	if initResult == nil || !initResult.OK {
		t.Fatalf("world engine not ready: %#v", initResult)
	}

	pkg, err := p.buildChapterRenderPackageWithError(ctx, 1, "")
	if err != nil {
		t.Fatalf("expected real WE strict sample path to be ready, got: %v", err)
	}
	if pkg.Snapshot.WorldTruthSource != "we_snapshot" {
		t.Fatalf("expected WorldTruthSource we_snapshot, got %q", pkg.Snapshot.WorldTruthSource)
	}
	if len(pkg.Snapshot.CharacterStates) == 0 {
		t.Fatal("expected CharacterStates from real WE strict sample path")
	}
	if len(pkg.Snapshot.RelevantObjects) == 0 {
		t.Fatal("expected RelevantObjects from real WE strict sample path")
	}
	t.Logf("✅ real WE strict sample path ready: source=%s chars=%d objects=%d",
		pkg.Snapshot.WorldTruthSource,
		len(pkg.Snapshot.CharacterStates),
		len(pkg.Snapshot.RelevantObjects),
	)
}
