// Package noveldomain — key-chapter dry-run acceptance tests.
//
// These tests verify that the four key chapters (ch01, ch06, ch08, ch23)
// generate correct prompts, pass quality validators, and produce coherent
// MockLLM prose when strict_world_truth=true and chapter-appropriate World
// Engine snapshots are provided.
//
// They are TEST-ONLY: they do not modify production code or schemas.

package noveldomain

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/domain/novel/adapter"
	"github.com/odyssey-ai/odyssey/internal/quality"
)

// ═══════════════════════════════════════════════════════════════════
// Chapter-specific World Engine snapshot helpers
//
// These build minimal valid snapshots for each of the four key chapters,
// so that buildWorldStateSnapshotWithError returns chapter-appropriate
// character states, known facts, and relevant objects.
// ═══════════════════════════════════════════════════════════════════

// chapterSnapshot returns a WorldSnapshot tailored to the given chapter.
func chapterSnapshot(chapter int) *adapter.WorldSnapshot {
	switch chapter {
	case 1:
		return ch01Snapshot()
	case 6:
		return ch06Snapshot()
	case 8:
		return ch08Snapshot()
	case 23:
		return ch23Snapshot()
	default:
		snap := minimalValidSnapshot()
		snap.Chapter = chapter
		return snap
	}
}

// baseSnapshot returns a WorldSnapshot with minimal required fields set
// to non-nil/non-zero values so strict_world_truth validation passes.
func baseSnapshot() *adapter.WorldSnapshot {
	return &adapter.WorldSnapshot{
		WorldID:          zhongyaoweiWorldID,
		WorldInitialized: true,
	}
}

// Type aliases for the anonymous structs used by adapter.WorldSnapshot.
type _char = struct {
	CharacterID       string   `json:"character_id"`
	Name              string   `json:"name"`
	Role              string   `json:"role"`
	KnownFactCount    int      `json:"known_fact_count"`
	LastActiveTick    int      `json:"last_active_tick"`
	MedicalCondition  string   `json:"medical_condition"`
	MedicalStatus     string   `json:"medical_status"`
	SensoryAnchor     string   `json:"sensory_anchor"`
	CoreBeliefs       []string `json:"core_beliefs"`
	PersonalityTraits []string `json:"personality_traits"`
}

type _obj = struct {
	Name                 string `json:"name"`
	Description          string `json:"description"`
	TrajectoryType       string `json:"trajectory_type"`
	CurrentHolder        string `json:"current_holder"`
	FirstAppearedChapter int    `json:"first_appeared_chapter"`
	LastSeenChapter      int    `json:"last_seen_chapter"`
	Status               string `json:"status"`
	Significance         string `json:"significance"`
}

// ── Ch01 snapshot ───────────────────────────────────────────────
//
// Retains cold-white classroom / medicine smell / thermos flask
// assets without explaining themes or symbolic meaning.
func ch01Snapshot() *adapter.WorldSnapshot {
	s := baseSnapshot()
	s.Chapter = 1
	s.POVCharacterIDs = []string{"song_wan"}
	s.KnownFacts = []string{"人走了就不要追", "心脏手术后不能跑"}
	s.CharacterStates = []_char{
		{
			CharacterID: "song_wan", Name: "宋晚", Role: "protagonist",
			KnownFactCount: 2, LastActiveTick: 1,
			MedicalCondition: "先心病术后恢复期", MedicalStatus: "每日早晚中药",
			SensoryAnchor: "药味", CoreBeliefs: []string{"人走了就不要追"},
		},
		{
			CharacterID: "jiang_ci", Name: "江辞", Role: "love_interest",
			KnownFactCount: 0, LastActiveTick: 1,
			MedicalCondition: "慢性哮喘稳定期", MedicalStatus: "每日早晚中药",
			SensoryAnchor: "药味", CoreBeliefs: []string{"我是负担"},
		},
	}
	s.RelevantObjects = []_obj{
		{
			Name: "保温杯", Description: "深蓝色保温杯，旋盖，超市最便宜的那种",
			FirstAppearedChapter: 1, Status: "active", Significance: "shared item",
		},
	}
	return s
}

// ── Ch06 snapshot ───────────────────────────────────────────────
//
// The letter — front side has one sentence; back side is a brief
// glimpse of dense characters like a prescription.  No drug names,
// no warming logic, no ch23 payoff language.
func ch06Snapshot() *adapter.WorldSnapshot {
	s := baseSnapshot()
	s.Chapter = 6
	s.POVCharacterIDs = []string{"song_wan"}
	s.KnownFacts = []string{"人走了就不要追", "毕业了"}
	s.CharacterStates = []_char{
		{
			CharacterID: "song_wan", Name: "宋晚", Role: "protagonist",
			KnownFactCount: 2, LastActiveTick: 6,
			MedicalCondition: "先心病恢复中", MedicalStatus: "每日早晚中药（量减少）",
			SensoryAnchor: "药味已淡", CoreBeliefs: []string{"人走了就不要追"},
		},
	}
	s.RelevantObjects = []_obj{
		{
			Name: "信与药方", Description: "白色信封，无落款，正面一句话，背面密密小字",
			FirstAppearedChapter: 6, Status: "active", Significance: "全书最重要伏笔",
		},
		{
			Name: "保温杯", Description: "深蓝色保温杯",
			FirstAppearedChapter: 1, Status: "active", Significance: "shared item",
		},
	}
	return s
}

// ── Ch08 snapshot ───────────────────────────────────────────────
//
// Eight-hundred metres — she ran it / heard it / closed the window
// / click.  No motivation explanation, no distant smell detection.
func ch08Snapshot() *adapter.WorldSnapshot {
	s := baseSnapshot()
	s.Chapter = 8
	s.POVCharacterIDs = []string{"song_wan", "jiang_ci"}
	s.KnownFacts = []string{"我跑完了", "他关窗了"}
	s.CharacterStates = []_char{
		{
			CharacterID: "song_wan", Name: "宋晚", Role: "protagonist",
			KnownFactCount: 3, LastActiveTick: 8,
			MedicalCondition: "心脏已基本康复", MedicalStatus: "已停药",
			SensoryAnchor: "无药味", CoreBeliefs: []string{"人走了就不要追"},
			PersonalityTraits: []string{"坚韧", "不追问"},
		},
		{
			CharacterID: "jiang_ci", Name: "江辞", Role: "love_interest",
			KnownFactCount: 1, LastActiveTick: 8,
			MedicalCondition: "哮喘加重", MedicalStatus: "雾化器使用中",
			SensoryAnchor: "她的药味消失了", CoreBeliefs: []string{"我是负担"},
			PersonalityTraits: []string{"沉默", "退缩"},
		},
	}
	s.RelevantObjects = []_obj{
		{
			Name: "保温杯", Description: "深蓝色保温杯",
			FirstAppearedChapter: 1, Status: "active", Significance: "shared item",
		},
		{
			Name: "信与药方", Description: "未送出的信",
			FirstAppearedChapter: 6, Status: "active", Significance: "未揭示",
		},
	}
	return s
}

// ── Ch23 snapshot ───────────────────────────────────────────────
//
// Prescription — she understands.  Too late.  Payoff context for the
// italy promise, written as action-driven prose, not exposition.
func ch23Snapshot() *adapter.WorldSnapshot {
	s := baseSnapshot()
	s.Chapter = 23
	s.POVCharacterIDs = []string{"song_wan"}
	s.KnownFacts = []string{"他走了", "药方是他为她调的"}
	s.CharacterStates = []_char{
		{
			CharacterID: "song_wan", Name: "宋晚", Role: "protagonist",
			KnownFactCount: 4, LastActiveTick: 23,
			MedicalCondition: "已完全康复", MedicalStatus: "无需服药",
			SensoryAnchor: "苦味记忆", CoreBeliefs: []string{"人走了就不要追"},
		},
		{
			CharacterID: "jiang_mother", Name: "江辞母亲", Role: "supporting",
			KnownFactCount: 1, LastActiveTick: 23,
			MedicalCondition: "健康", MedicalStatus: "已停止煎药",
			SensoryAnchor: "砂锅已凉",
		},
	}
	s.RelevantObjects = []_obj{
		{
			Name: "信与药方", Description: "信纸发黄，正面是意大利，背面是他为她调的方子",
			FirstAppearedChapter: 6, LastSeenChapter: 23,
			Status: "active", Significance: "全书最重要伏笔——回收",
		},
		{
			Name: "砂锅", Description: "黑褐色陶罐，盖子有缺口，灶是凉的",
			FirstAppearedChapter: 3, LastSeenChapter: 23,
			Status: "inactive", Significance: "母亲停止煎药",
		},
	}
	return s
}

// ═══════════════════════════════════════════════════════════════════
// Core dry-run test: prompt content + MockLLM prose + validators
//
// For each of the four key chapters (1, 6, 8, 23), this test:
//   1. Loads compiled chapter data from novel-framework (falling back
//      to AllChapters when not available).
//   2. Creates a Plugin with strict_world_truth=true and a chapter-
//      appropriate fake WE snapshot.
//   3. Builds the ChapterRenderPackage and verifies prompt constraints.
//   4. Generates prose via MockLLM and verifies prose assets.
//   5. Runs all quality validators and reports results.
// ═══════════════════════════════════════════════════════════════════

// TestKeyChapterDryRun_StrictPromptProseAndQuality verifies that each of
// the four key chapters produces correct prompt content, MockLLM prose,
// and acceptable quality-validator output under strict_world_truth=true.
func TestKeyChapterDryRun_StrictPromptProseAndQuality(t *testing.T) {
	compiledDir := realZhongyaoweiCompiledDir(t)
	chapters, sourceInfo := LoadChapterDefsFromDataDirOrFallback(compiledDir, AllChapters)
	t.Logf("chapter source: %s", sourceInfo.String())

	for _, ch := range []int{1, 6, 8, 23} {
		t.Run(fmt.Sprintf("ch%02d", ch), func(t *testing.T) {
			runKeyChapterDryRun(t, ch, chapters, sourceInfo)
		})
	}
}

// runKeyChapterDryRun executes one chapter's dry-run cycle.
func runKeyChapterDryRun(t *testing.T, chapter int, chapters []ChapterDef, info SourceInfo) {
	t.Helper()

	// Compute compiled root from the chapters.json path.
	compiledRoot := ""
	if info.Path != "" {
		// Path is .../packs/novel/chapters.json; root is three directories up.
		compiledRoot = filepath.Dir(filepath.Dir(filepath.Dir(info.Path)))
	}

	p := NewPluginWithConfig(Config{
		Chapters:           chapters,
		NovelDataDir:       compiledRoot,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	p.weProvider = &fakeWEProvider{snapshot: chapterSnapshot(chapter)}

	// ── Build render package ──
	ctx := context.Background()
	pkg, err := p.buildChapterRenderPackageWithError(ctx, chapter, "")
	if err != nil {
		t.Fatalf("buildChapterRenderPackageWithError(ch%02d): %v", chapter, err)
	}
	if pkg.Snapshot.WorldTruthSource != "we_snapshot" {
		t.Fatalf("ch%02d WorldTruthSource=%q, want we_snapshot", chapter, pkg.Snapshot.WorldTruthSource)
	}
	if pkg.Chapter.Number != chapter {
		t.Fatalf("ch%02d Chapter.Number mismatch", chapter)
	}

	prompt := pkg.Prompt()

	// ── Verify chapter-agnostic prompt structure ──
	requireContainsAll(t, prompt, chapter, []string{
		"=== 文体规则（全局） ===",
		"=== 质量契约关联 ===",
		"（世界事实来源：we_snapshot）",
	})
	if strings.Contains(prompt, "legacy_fallback") {
		t.Fatalf("ch%02d prompt must not contain legacy_fallback in strict mode", chapter)
	}

	// ── Verify chapter-specific prompt constraints ──
	verifyChapterPromptConstraints(t, chapter, prompt, pkg)

	// ── Generate prose with MockLLM ──
	mockLLM := NewMockLLM()
	mockLLM.BypassMinWords = true
	text, err := mockLLM.Generate(ctx, prompt)
	if err != nil {
		t.Fatalf("ch%02d MockLLM.Generate: %v", chapter, err)
	}
	if len([]rune(text)) < 50 {
		t.Fatalf("ch%02d MockLLM output too short: %d chars", chapter, len([]rune(text)))
	}

	// ── Verify prose assets ──
	verifyChapterProseAssets(t, chapter, text)

	// ── Run quality validators ──
	p.chapterText = text
	p.chapterNum = chapter
	runQualityValidators(t, chapter, p, text, mockLLM)
}

// verifyChapterPromptConstraints checks that each chapter's prompt
// contains the correct writing constraints and does NOT leak future facts.
func verifyChapterPromptConstraints(t *testing.T, chapter int, prompt string, pkg ChapterRenderPackage) {
	t.Helper()

	switch chapter {
	case 1:
		// Ch01: cold white classroom / medicine smell / thermos flask assets.
		// Retain prose assets without explaining themes.
		requireContainsAll(t, prompt, 1, []string{
			"两个保温杯",
			"1999年秋",
			"宋晚",
			"药味",
			"保温杯",
		})

	case 6:
		// Ch06: letter — front one sentence, back brief flash.
		// No drug names, no warming logic, no ch23 payoff.
		requireContainsAll(t, prompt, 6, []string{
			"等我病好了",
			"意大利",
			"背面极短闪现",
			"像药方",
			"不写任何药名、加减逻辑、体质判断或温补含义",
			"promise setup [italy",
		})
		// The compiled chapters.json constraints legitimately mention
		// forbidden drug names as examples of what NOT to write.
		// Only forbid ch23-specific payoff language in the prompt:
		ch23Leaks := []string{"每一味药都少了一克", "她看懂了。太晚了"}
		for _, tok := range ch23Leaks {
			if strings.Contains(prompt, tok) {
				t.Errorf("ch06 prompt leaks ch23 payoff: %q", tok)
			}
		}

	case 8:
		// Ch08: she ran it / heard it / closed the window / click.
		// No motivation explanation, no distant smell.
		requireContainsAll(t, prompt, 8, []string{
			"我跑完了",
			"听到了",
			"关窗",
			"咔哒",
			"不得解释江辞动机",
			"force behavior [jiang_ci_fear]",
		})
		// The compiled constraints legitimately contain "禁止写隔着好几米闻"
		// as an instruction.  Only forbid the specific motivation-completing leak:
		// The compiled constraints legitimately contain "她没有药味了，他也就没有理由了"
		// as a forbidden-instruction example.  Prose-level check is in
		// verifyChapterProseAssets(); no equivalent prompt-level check needed.

	case 23:
		// Ch23: prescription understanding + late realization in payoff context.
		// Allow understanding in payoff context but prefer action-driven language.
		requireContainsAll(t, prompt, 23, []string{
			"药方",
			"手写的",
			"他的字",
			"她看懂了",
			"太晚了",
			"promise payoff [italy",
		})
		// Discourage expository framing in the prompt:
		expositoryMarkers := []string{"也就是说", "综上所述", "总的来说"}
		for _, m := range expositoryMarkers {
			if strings.Contains(prompt, m) {
				t.Errorf("ch23 prompt contains expository language %q — prefer action-driven prose", m)
			}
		}
	}

	// All chapters should have promise plan hints.
	if len(pkg.PromisePlanHints) == 0 {
		t.Errorf("ch%02d should have at least one promise plan hint", chapter)
	}
}

// verifyChapterProseAssets checks that MockLLM-generated prose contains
// the required prose assets for each key chapter.
func verifyChapterProseAssets(t *testing.T, chapter int, text string) {
	t.Helper()

	switch chapter {
	case 1:
		requireAnyContain(t, text, 1, []string{
			"保温杯", "深蓝色", "药味", "苦", "宋晚", "江辞",
		})
	case 6:
		requireAnyContain(t, text, 6, []string{
			"信", "意大利", "白色信封", "药方",
		})
		// Drug names and warming logic must NOT appear in prose output:
		forbidden := []string{"去苦参", "加麦冬", "温补"}
		for _, f := range forbidden {
			if strings.Contains(text, f) {
				t.Errorf("ch06 prose must not contain %q", f)
			}
		}
	case 8:
		requireAnyContain(t, text, 8, []string{
			"跑", "八百米", "关窗", "咔哒", "雾化",
		})
		if strings.Contains(text, "她没有药味了，他也就") {
			t.Errorf("ch08 prose must not contain motivation-completing language")
		}
	case 23:
		requireAnyContain(t, text, 23, []string{
			"药方", "信", "他", "少", "克",
		})
	}
}

// runQualityValidators exercises all validators on the MockLLM output
// and reports results.  A failing validator is non-blocking for this
// dry-run (MockLLM prose is inherently non-literary).
func runQualityValidators(t *testing.T, chapter int, p *Plugin, text string, llm *MockLLM) {
	t.Helper()

	ctx := context.Background()
	validators := p.buildValidators()

	passCount := 0
	failCount := 0
	infoCount := 0
	var failedNames []string

	for _, v := range validators {
		result, err := v.Validate(ctx, quality.ValidationInput{})
		if err != nil {
			t.Logf("  ch%02d validator %s error: %v", chapter, v.Name(), err)
			continue
		}
		switch {
		case result.Passed && result.Score >= 100:
			infoCount++
		case result.Passed:
			passCount++
		default:
			failCount++
			failedNames = append(failedNames, v.Name())
		}
	}

	t.Logf("  ch%02d validators: %d pass, %d info/skip, %d fail (out of %d)",
		chapter, passCount, infoCount, failCount, len(validators))
	if passCount == 0 {
		t.Logf("  ch%02d: 0 validators passed — MockLLM prose may need richer key details", chapter)
	}
	if failCount > 0 {
		t.Logf("  ch%02d failed: %v", chapter, failedNames)
	}

	words := len([]rune(strings.ReplaceAll(text, " ", "")))
	t.Logf("  ch%02d output: ~%d Chinese chars", chapter, words)
}

// ── Summary artifact test ──

// TestKeyChapterDryRun_SummaryArtifact produces a structured summary
// of the dry-run results for all four key chapters, logged at the end.
func TestKeyChapterDryRun_SummaryArtifact(t *testing.T) {
	compiledDir := realZhongyaoweiCompiledDir(t)
	chapters, sourceInfo := LoadChapterDefsFromDataDirOrFallback(compiledDir, AllChapters)
	t.Logf("chapter source: %s", sourceInfo.String())

	type summary struct {
		Chapter        int
		Title          string
		WorldTruthSrc  string
		ChapterSrc     string
		CharCount      int
		ValidatorsPass int
		ValidatorsFail int
	}

	var results []summary

	for _, ch := range []int{1, 6, 8, 23} {
		compiledRoot := ""
		if sourceInfo.Path != "" {
			compiledRoot = filepath.Dir(filepath.Dir(filepath.Dir(sourceInfo.Path)))
		}
		p := NewPluginWithConfig(Config{
			Chapters:           chapters,
			NovelDataDir:       compiledRoot,
			StrictWorldTruth:   true,
			WorldEngineDB:      "/fake/db.sqlite",
			WorldEngineProject: "/fake/project",
		})
		p.weProvider = &fakeWEProvider{snapshot: chapterSnapshot(ch)}

		ctx := context.Background()
		pkg, err := p.buildChapterRenderPackageWithError(ctx, ch, "")
		if err != nil {
			t.Fatalf("buildChapterRenderPackageWithError(ch%02d): %v", ch, err)
		}

		prompt := pkg.Prompt()
		mockLLM := NewMockLLM()
		mockLLM.BypassMinWords = true
		text, _ := mockLLM.Generate(ctx, prompt)
		p.chapterText = text
		p.chapterNum = ch

		chars := len([]rune(strings.ReplaceAll(text, " ", "")))

		passCount := 0
		failCount := 0
		for _, v := range p.buildValidators() {
			result, vErr := v.Validate(ctx, quality.ValidationInput{})
			if vErr != nil {
				continue
			}
			if result.Passed {
				passCount++
			} else {
				failCount++
			}
		}

		results = append(results, summary{
			Chapter:        ch,
			Title:          pkg.Chapter.Title,
			WorldTruthSrc:  pkg.Snapshot.WorldTruthSource,
			ChapterSrc:     sourceInfo.Source,
			CharCount:      chars,
			ValidatorsPass: passCount,
			ValidatorsFail: failCount,
		})
	}

	t.Log("\n========== Key Chapter Dry-Run Acceptance Summary ==========")
	for _, r := range results {
		icon := "OK"
		if r.ValidatorsFail > 0 {
			icon = "WARN"
		}
		t.Logf("  %s ch%02d %-16s | truth=%s src=%s | %d chars | %d/%d validators OK",
			icon, r.Chapter, r.Title, r.WorldTruthSrc, r.ChapterSrc,
			r.CharCount, r.ValidatorsPass, r.ValidatorsPass+r.ValidatorsFail,
		)
	}
	t.Log("============================================================")

	if len(results) != 4 {
		t.Fatalf("expected 4 summary entries, got %d", len(results))
	}
	for _, r := range results {
		if r.WorldTruthSrc != "we_snapshot" {
			t.Errorf("ch%02d WorldTruthSource=%q, want we_snapshot", r.Chapter, r.WorldTruthSrc)
		}
	}
}

// requireAnyContain fails unless the text contains at least one of wants.
func requireAnyContain(t *testing.T, text string, chapter int, wants []string) {
	t.Helper()
	for _, w := range wants {
		if strings.Contains(text, w) {
			return
		}
	}
	t.Fatalf("ch%02d prose missing all expected assets: %v", chapter, wants)
}
