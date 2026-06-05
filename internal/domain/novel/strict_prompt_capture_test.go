package noveldomain

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

type chapterPromptCapture struct {
	Chapter                      int
	Title                        string
	Prompt                       string
	WorldTruthSource             string
	ChapterSource                string
	HasProseStyle                bool
	HasPromisePlanHints          bool
	HasQualityContract           bool
	HasDramaticIrony             bool
	QualityContractSchemaVersion string
	PromisePlanHints             []string
}

func buildStrictPromptCapture(t *testing.T, chapter int) chapterPromptCapture {
	t.Helper()

	compiledDir := realZhongyaoweiCompiledDir(t)
	chapters, sourceInfo := LoadChapterDefsFromDataDirOrFallback(compiledDir, AllChapters)
	if sourceInfo.Source != "v2_packs_novel" {
		t.Fatalf("expected compiled chapters from v2 packs/novel, got %s", sourceInfo.String())
	}

	p := NewPluginWithConfig(Config{
		Chapters:           chapters,
		NovelDataDir:       compiledDir,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	p.weProvider = &fakeWEProvider{snapshot: minimalValidSnapshot()}

	pkg, err := p.buildChapterRenderPackageWithError(context.Background(), chapter, "")
	if err != nil {
		t.Fatalf("buildChapterRenderPackageWithError(ch%02d): %v", chapter, err)
	}

	prompt := pkg.Prompt()
	schemaVersion := ""
	if pkg.QualityContract != nil {
		schemaVersion = pkg.QualityContract.SchemaVersion
	}

	return chapterPromptCapture{
		Chapter:                      chapter,
		Title:                        pkg.Chapter.Title,
		Prompt:                       prompt,
		WorldTruthSource:             pkg.Snapshot.WorldTruthSource,
		ChapterSource:                sourceInfo.Source,
		HasProseStyle:                strings.Contains(prompt, "=== 文体规则（全局） ==="),
		HasPromisePlanHints:          strings.Contains(prompt, "=== 承诺/力场提示 ==="),
		HasQualityContract:           strings.Contains(prompt, "=== 质量契约关联 ==="),
		HasDramaticIrony:             strings.Contains(prompt, "=== 戏剧性反讽"),
		QualityContractSchemaVersion: schemaVersion,
		PromisePlanHints:             append([]string(nil), pkg.PromisePlanHints...),
	}
}

func requireContainsAll(t *testing.T, prompt string, chapter int, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(prompt, want) {
			t.Fatalf("ch%02d prompt missing %q", chapter, want)
		}
	}
}

func requireContainsAny(t *testing.T, prompt string, chapter int, wants []string) {
	t.Helper()
	for _, want := range wants {
		if strings.Contains(prompt, want) {
			return
		}
	}
	t.Fatalf("ch%02d prompt missing all expected markers: %v", chapter, wants)
}

func TestStrictPromptCapture_KeyChaptersDryRun(t *testing.T) {
	captures := map[int]chapterPromptCapture{}
	for _, ch := range []int{1, 6, 8, 23} {
		captures[ch] = buildStrictPromptCapture(t, ch)
	}

	for _, ch := range []int{1, 6, 8, 23} {
		cap := captures[ch]
		if cap.WorldTruthSource != "we_snapshot" {
			t.Fatalf("ch%02d WorldTruthSource=%q, want we_snapshot", ch, cap.WorldTruthSource)
		}
		if cap.ChapterSource != "v2_packs_novel" {
			t.Fatalf("ch%02d ChapterSource=%q, want v2_packs_novel", ch, cap.ChapterSource)
		}
		if strings.Contains(cap.Prompt, "legacy_fallback") {
			t.Fatalf("ch%02d prompt should not contain legacy_fallback in strict mode", ch)
		}
		if !strings.Contains(cap.Prompt, "（世界事实来源：we_snapshot）") {
			t.Fatalf("ch%02d prompt missing world truth source marker", ch)
		}
		if !cap.HasQualityContract {
			t.Fatalf("ch%02d prompt missing quality contract section", ch)
		}
		if cap.QualityContractSchemaVersion == "" {
			t.Fatalf("ch%02d quality contract schema version should not be empty", ch)
		}
		if cap.HasDramaticIrony {
			t.Fatalf("ch%02d strict prompt should not contain DramaticIrony from local reader knowledge", ch)
		}
	}

	requireContainsAll(t, captures[1].Prompt, 1, []string{
		"两个保温杯",
		"=== 文体规则（全局） ===",
		"=== 质量契约关联 ===",
		"quality_contract_v0.2",
	})

	ch6 := captures[6]
	if !ch6.HasProseStyle {
		t.Fatal("ch06 prompt should contain prose_style section")
	}
	if !ch6.HasPromisePlanHints {
		t.Fatal("ch06 prompt should contain promise_plan hints section")
	}
	if len(ch6.PromisePlanHints) == 0 {
		t.Fatal("ch06 should have promise plan hints")
	}
	requireContainsAll(t, ch6.Prompt, 6, []string{
		"背面极短闪现：背面也有字，密密的，像药方",
		"不写任何药名、加减逻辑、体质判断或温补含义",
		"不写去苦参、加麦冬、温补；不把意大利、药方、病好连起来",
		"=== 承诺/力场提示 ===",
		"promise setup [italy/high-weight]",
	})
	requireContainsAny(t, ch6.Prompt, 6, []string{
		"信纸折法清楚：对折两次、正面朝上；她只完整看到正面",
		"信出现，正面一句话，背面只极短闪现；读者知道它重要，宋晚不知道。",
	})
	if strings.Contains(ch6.Prompt, "她看懂了：每一味药都少了一克") {
		t.Fatal("ch06 prompt should not leak ch23 payoff language")
	}

	ch8 := captures[8]
	if !ch8.HasProseStyle {
		t.Fatal("ch08 prompt should contain prose_style section")
	}
	if !ch8.HasPromisePlanHints {
		t.Fatal("ch08 prompt should contain promise_plan hints section")
	}
	requireContainsAll(t, ch8.Prompt, 8, []string{
		"我跑完了",
		"听到了",
		"关窗",
		"咔哒",
		"不得解释江辞动机",
		"禁止写隔着好几米闻到她身上的药味",
		"force behavior [jiang_ci_fear]: 她跑完八百米后退出她的生活",
	})

	ch23 := captures[23]
	if !ch23.HasPromisePlanHints {
		t.Fatal("ch23 prompt should contain promise_plan hints section")
	}
	requireContainsAll(t, ch23.Prompt, 23, []string{
		"她看懂了。太晚了。",
		"药方——手写的，他的字",
		"promise payoff [italy/high-weight]",
	})
	requireContainsAny(t, ch23.Prompt, 23, []string{
		"药方上的每一味药少一克",
		"她回徐州——母亲让她整理旧物",
		"她去找他——找到了他的电话",
	})

	for _, ch := range []int{1, 6, 8, 23} {
		cap := captures[ch]
		t.Logf("✅ strict prompt capture ch%02d %s: source=%s chapter_source=%s prose_style=%v promise_hints=%d quality_contract=%v dramatic_irony=%v",
			cap.Chapter,
			cap.Title,
			cap.WorldTruthSource,
			cap.ChapterSource,
			cap.HasProseStyle,
			len(cap.PromisePlanHints),
			cap.HasQualityContract,
			cap.HasDramaticIrony,
		)
	}
}

func TestStrictPromptCapture_DryRunArtifactSummary(t *testing.T) {
	var summaries []string
	for _, ch := range []int{1, 6, 8, 23} {
		cap := buildStrictPromptCapture(t, ch)
		summaries = append(summaries, fmt.Sprintf("ch%02d:%s:%s:%t:%t:%t",
			ch,
			cap.WorldTruthSource,
			cap.ChapterSource,
			cap.HasProseStyle,
			cap.HasPromisePlanHints,
			cap.HasQualityContract,
		))
	}

	if len(summaries) != 4 {
		t.Fatalf("expected 4 dry-run summaries, got %d", len(summaries))
	}
	for _, line := range summaries {
		if !strings.Contains(line, "we_snapshot") {
			t.Fatalf("dry-run artifact summary missing we_snapshot: %s", line)
		}
		if strings.Contains(line, "legacy_fallback") {
			t.Fatalf("dry-run artifact summary should not contain legacy_fallback: %s", line)
		}
	}
	t.Logf("✅ dry-run artifact summary: %v", summaries)
}
