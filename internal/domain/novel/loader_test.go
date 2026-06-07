package noveldomain

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

func TestLoadChaptersJSON(t *testing.T) {
	outputDir := t.TempDir()
	jsonPath := "/tmp/novel-test-v2/chapters.json"
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		// Fallback to old path
		jsonPath = "/tmp/novel-test-output/chapters.json"
		data, err = os.ReadFile(jsonPath)
		if err != nil {
			t.Fatalf("cannot find chapters.json: %v", err)
		}
	}

	tmpPath := filepath.Join(outputDir, "chapters.json")
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		t.Fatal(err)
	}

	chapters, err := loadChaptersJSON(tmpPath)
	if err != nil {
		t.Fatalf("loadChaptersJSON failed: %v", err)
	}
	if len(chapters) != 25 {
		t.Fatalf("expected 25 chapters, got %d", len(chapters))
	}
	if chapters[0].Title != "两个保温杯" {
		t.Fatalf("expected ch01 title 两个保温杯, got %s", chapters[0].Title)
	}
	if chapters[0].POV != "song_wan" {
		t.Fatalf("expected ch01 POV song_wan, got %s", chapters[0].POV)
	}
	// Verify new fields from expanded YAML Schema
	if len(chapters[0].KeyDetails) == 0 {
		t.Fatal("expected ch01 key_details to be loaded from YAML")
	}
	if len(chapters[0].Constraints) == 0 {
		t.Fatal("expected ch01 constraints to be loaded from YAML")
	}
	if chapters[0].BeatType == "" {
		t.Fatal("expected ch01 beat_type to be loaded from YAML")
	}
	t.Logf("✅ chapters.json: %d chapters loaded correctly with all fields", len(chapters))
	t.Logf("   ch01: %s (POV=%s, vol=%s, kd=%d, con=%d, beat=%s)",
		chapters[0].Title, chapters[0].POV, chapters[0].Volume,
		len(chapters[0].KeyDetails), len(chapters[0].Constraints), chapters[0].BeatType)
}

func TestLoadCharacterSeedJSON(t *testing.T) {
	outputDir := t.TempDir()

	data, err := os.ReadFile("/tmp/novel-test-output/character_seed.json")
	if err != nil {
		t.Fatal(err)
	}

	tmpPath := filepath.Join(outputDir, "character_seed.json")
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		t.Fatal(err)
	}

	seed, err := loadCharacterSeedJSON(tmpPath)
	if err != nil {
		t.Fatalf("loadCharacterSeedJSON failed: %v", err)
	}
	if len(seed.Characters) != 10 {
		t.Fatalf("expected 10 characters, got %d", len(seed.Characters))
	}
	if len(seed.PlotThreads) == 0 {
		t.Fatal("expected non-empty plot_threads")
	}

	t.Logf("✅ character_seed.json: %d chars, %d threads, %d objects, %d meta beliefs",
		len(seed.Characters), len(seed.PlotThreads), len(seed.Objects), len(seed.MetaBeliefs))

	// Verify first character has known_facts
	if len(seed.Characters) > 0 {
		c := seed.Characters[0]
		kf, _ := c["known_facts"].([]any)
		if len(kf) == 0 {
			t.Fatal("expected first character to have known_facts")
		}
		t.Logf("   first char: %s, known_facts=%d", c["name"], len(kf))
	}
}

func TestSeedCharactersFromData(t *testing.T) {
	data, err := os.ReadFile("/tmp/novel-test-output/character_seed.json")
	if err != nil {
		t.Fatal(err)
	}

	var seed NovelSeedData
	if err := json.Unmarshal(data, &seed); err != nil {
		t.Fatal(err)
	}

	writes := SeedCharactersFromData(&seed)
	if len(writes) == 0 {
		t.Fatal("expected non-empty character writes")
	}
	t.Logf("✅ SeedCharactersFromData: %d knowledge writes", len(writes))
}

func TestLoadNovelData_LegacyFlatDir(t *testing.T) {
	dir := t.TempDir()
	chaptersJSON := `[{"number":1,"title":"两个保温杯","pov":"song_wan","word_target":6000,"key_details":["苏挽发现保温杯","药味记忆"],"constraints":["不直接解释"],"beat_type":"opening"}]`
	if err := os.WriteFile(filepath.Join(dir, "chapters.json"), []byte(chaptersJSON), 0644); err != nil {
		t.Fatal(err)
	}
	seedJSON := `{"characters":[{"name":"苏挽","role":"protagonist"}],"plot_threads":[],"objects":[],"foreshadowing":[],"narrative_goals":[],"meta_beliefs":[],"world_facts":[]}`
	if err := os.WriteFile(filepath.Join(dir, "character_seed.json"), []byte(seedJSON), 0644); err != nil {
		t.Fatal(err)
	}

	chapters, seed, err := LoadNovelData(dir)
	if err != nil {
		t.Fatalf("LoadNovelData legacy: %v", err)
	}
	if len(chapters) != 1 {
		t.Fatalf("expected 1 chapter, got %d", len(chapters))
	}
	if chapters[0].Title != "两个保温杯" {
		t.Fatalf("expected title 两个保温杯, got %s", chapters[0].Title)
	}
	if seed == nil {
		t.Fatal("expected non-nil seed in legacy mode")
	}
	if len(seed.Characters) != 1 {
		t.Fatalf("expected 1 character, got %d", len(seed.Characters))
	}
	t.Logf("✅ legacy flat dir: 1 chapter, 1 character loaded")
}

func TestLoadNovelData_V2PacksDir(t *testing.T) {
	dir := t.TempDir()
	packsDir := filepath.Join(dir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}
	chaptersJSON := `[{"number":1,"title":"两个保温杯","pov":"song_wan","word_target":6000,"key_details":["苏挽发现保温杯","药味记忆"],"constraints":["不直接解释"],"beat_type":"opening"}]`
	if err := os.WriteFile(filepath.Join(packsDir, "chapters.json"), []byte(chaptersJSON), 0644); err != nil {
		t.Fatal(err)
	}
	seedJSON := `{"characters":[{"name":"苏挽","role":"protagonist"}],"plot_threads":[],"objects":[],"foreshadowing":[],"narrative_goals":[],"meta_beliefs":[],"world_facts":[]}`
	if err := os.WriteFile(filepath.Join(packsDir, "character_seed.json"), []byte(seedJSON), 0644); err != nil {
		t.Fatal(err)
	}

	chapters, seed, err := LoadNovelData(dir)
	if err != nil {
		t.Fatalf("LoadNovelData v2: %v", err)
	}
	if len(chapters) != 1 {
		t.Fatalf("expected 1 chapter, got %d", len(chapters))
	}
	if chapters[0].Title != "两个保温杯" {
		t.Fatalf("expected title 两个保温杯, got %s", chapters[0].Title)
	}
	if seed == nil {
		t.Fatal("expected non-nil seed in v2 mode")
	}
	t.Logf("✅ v2 packs/novel dir: 1 chapter, 1 character loaded")
}

func TestLoadNovelData_V2PacksPrefersV2(t *testing.T) {
	dir := t.TempDir()
	// Create v1 (should be ignored when v2 exists)
	v1Chapters := `[{"number":1,"title":"v1_title","pov":"v1_pov","word_target":1000}]`
	if err := os.WriteFile(filepath.Join(dir, "chapters.json"), []byte(v1Chapters), 0644); err != nil {
		t.Fatal(err)
	}
	// Create v2 (should be preferred)
	packsDir := filepath.Join(dir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}
	v2Chapters := `[{"number":1,"title":"v2_title","pov":"v2_pov","word_target":6000,"key_details":["kd1"],"constraints":["c1"],"beat_type":"opening"}]`
	if err := os.WriteFile(filepath.Join(packsDir, "chapters.json"), []byte(v2Chapters), 0644); err != nil {
		t.Fatal(err)
	}

	chapters, _, err := LoadNovelData(dir)
	if err != nil {
		t.Fatalf("LoadNovelData v2 prefer: %v", err)
	}
	if chapters[0].Title != "v2_title" {
		t.Fatalf("expected v2_title, got %s (v2 should be preferred over v1)", chapters[0].Title)
	}
	t.Logf("✅ v2 preferred over v1: title=%s", chapters[0].Title)
}

func TestLoadNovelData_MissingChapters(t *testing.T) {
	dir := t.TempDir()
	_, _, err := LoadNovelData(dir)
	if err == nil {
		t.Fatal("expected error for missing chapters.json")
	}
	t.Logf("✅ missing chapters returns error: %v", err)
}

func TestLoadNovelData_MissingSeedDegrades(t *testing.T) {
	dir := t.TempDir()
	chaptersJSON := `[{"number":1,"title":"test","pov":"test","word_target":1000,"key_details":["kd1"],"constraints":["c1"],"beat_type":"opening"}]`
	if err := os.WriteFile(filepath.Join(dir, "chapters.json"), []byte(chaptersJSON), 0644); err != nil {
		t.Fatal(err)
	}

	chapters, seed, err := LoadNovelData(dir)
	if err != nil {
		t.Fatalf("LoadNovelData should succeed even without seed: %v", err)
	}
	if len(chapters) != 1 {
		t.Fatalf("expected 1 chapter, got %d", len(chapters))
	}
	if seed != nil {
		t.Fatal("expected nil seed when character_seed.json is missing")
	}
	t.Logf("✅ missing seed degrades gracefully: chapters loaded, seed nil")
}

func TestLoadChapterDefsFromDataDirOrFallback_EmptyDataDir(t *testing.T) {
	defs, info := LoadChapterDefsFromDataDirOrFallback("", nil)
	if info.Source != "fallback_all_chapters" {
		t.Fatalf("expected fallback source, got %s", info.Source)
	}
	if defs != nil {
		t.Fatal("expected nil defs when fallback is nil")
	}
	t.Logf("✅ empty data dir: %s", info.String())
}

func TestLoadChapterDefsFromDataDirOrFallback_FallbackUsed(t *testing.T) {
	defs, info := LoadChapterDefsFromDataDirOrFallback(t.TempDir(), AllChapters[:2])
	if info.Source != "fallback_all_chapters" {
		t.Fatalf("expected fallback source, got %s", info.Source)
	}
	if len(defs) != 2 {
		t.Fatalf("expected 2 fallback chapters, got %d", len(defs))
	}
	t.Logf("✅ missing chapters: %s", info.String())
}

func TestLoadChapterDefsFromDataDirOrFallback_LegacyFlat(t *testing.T) {
	dir := t.TempDir()
	chaptersJSON := `[{"number":1,"title":"test","pov":"p1","word_target":1000,"key_details":["d1"],"constraints":["c1"],"beat_type":"opening"}]`
	if err := os.WriteFile(filepath.Join(dir, "chapters.json"), []byte(chaptersJSON), 0644); err != nil {
		t.Fatal(err)
	}

	defs, info := LoadChapterDefsFromDataDirOrFallback(dir, AllChapters)
	if info.Source != "legacy_flat" {
		t.Fatalf("expected legacy_flat source, got %s", info.Source)
	}
	if len(defs) != 1 {
		t.Fatalf("expected 1 chapter, got %d", len(defs))
	}
	if defs[0].Title != "test" {
		t.Fatalf("expected title 'test', got %s", defs[0].Title)
	}
	t.Logf("✅ legacy flat: %s", info.String())
}

func TestLoadChapterDefsFromDataDirOrFallback_V2Packs(t *testing.T) {
	dir := t.TempDir()
	packsDir := filepath.Join(dir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}
	chaptersJSON := `[{"number":1,"title":"v2_title","pov":"v2","word_target":6000,"key_details":["kd1"],"constraints":["c1"],"beat_type":"opening"}]`
	if err := os.WriteFile(filepath.Join(packsDir, "chapters.json"), []byte(chaptersJSON), 0644); err != nil {
		t.Fatal(err)
	}

	defs, info := LoadChapterDefsFromDataDirOrFallback(dir, AllChapters)
	if info.Source != "v2_packs_novel" {
		t.Fatalf("expected v2_packs_novel source, got %s", info.Source)
	}
	if len(defs) != 1 {
		t.Fatalf("expected 1 chapter, got %d", len(defs))
	}
	if defs[0].Title != "v2_title" {
		t.Fatalf("expected title 'v2_title', got %s", defs[0].Title)
	}
	t.Logf("✅ v2 packs: %s", info.String())
}

func TestSeedWorldFactsFromData(t *testing.T) {
	data, _ := os.ReadFile("/tmp/novel-test-output/character_seed.json")
	var seed NovelSeedData
	json.Unmarshal(data, &seed)

	writes := SeedWorldFactsFromData(&seed)
	if len(writes) == 0 {
		t.Fatal("expected non-empty world fact writes")
	}
	t.Logf("✅ SeedWorldFactsFromData: %d knowledge writes", len(writes))
}

func TestLoadProseStyle_V2PacksDir(t *testing.T) {
	dir := t.TempDir()
	packsDir := filepath.Join(dir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}
	// JSON matching the real compiled prose_style.json shape.
	proseStyleJSON := `{
		"global_rules": [
			{
				"constraint_id": "hard_ch06_letter_anti_leak",
				"description": "第6章信背面只能极短闪现为密密小字，像药方；不得写药名、加减逻辑、体质判断或用途",
				"priority": "critical",
				"count_check": false,
				"max_occurrences": 0,
				"pov_ban": []
			},
			{
				"constraint_id": "hard_ch08_window_no_explanation",
				"description": "第8章只保留'我跑完了/听到了/关窗/咔哒'动作骨架，不得解释江辞动机",
				"priority": "critical",
				"count_check": false,
				"max_occurrences": 0,
				"pov_ban": []
			}
		],
		"chapter_forbidden": {
			"6": ["不写药名/加减逻辑/温补", "不解释信背面含义"],
			"8": ["不解释江辞动机", "禁止远距离闻味", "禁止出现她没有药味了他也就没有理由了"]
		},
		"character_voices": {
			"song_wan": {"name": "宋晚", "narrative_voice": "full"},
			"jiang_ci": {"name": "江辞", "narrative_voice": "minimal"},
			"su_nianbei": {"name": "苏念北", "narrative_voice": "spoken"}
		}
	}`
	if err := os.WriteFile(filepath.Join(packsDir, "prose_style.json"), []byte(proseStyleJSON), 0644); err != nil {
		t.Fatal(err)
	}

	ps := LoadProseStyle(dir)
	if ps == nil {
		t.Fatal("expected non-nil ProseStyle")
	}
	if len(ps.GlobalRules) != 2 {
		t.Fatalf("expected 2 global_rules, got %d", len(ps.GlobalRules))
	}
	if ps.GlobalRules[0].Description != "第6章信背面只能极短闪现为密密小字，像药方；不得写药名、加减逻辑、体质判断或用途" {
		t.Fatalf("global rule 0 description mismatch:\ngot  %q\nwant %q",
			ps.GlobalRules[0].Description,
			"第6章信背面只能极短闪现为密密小字，像药方；不得写药名、加减逻辑、体质判断或用途")
	}
	if ps.GlobalRules[0].Priority != "critical" {
		t.Fatalf("expected priority 'critical', got %q", ps.GlobalRules[0].Priority)
	}
	if len(ps.ChapterForbidden) != 2 {
		t.Fatalf("expected 2 chapter_forbidden entries, got %d", len(ps.ChapterForbidden))
	}
	ch6Rules := ps.ChapterForbidden["6"]
	if len(ch6Rules) != 2 {
		t.Fatalf("expected 2 rules for chapter 6, got %d", len(ch6Rules))
	}
	if ps.CharacterVoices["song_wan"].Name != "宋晚" {
		t.Fatalf("expected CharacterVoices[song_wan].Name == '宋晚', got %q", ps.CharacterVoices["song_wan"].Name)
	}
	if ps.CharacterVoices["jiang_ci"].NarrativeVoice != "minimal" {
		t.Fatalf("expected CharacterVoices[jiang_ci].NarrativeVoice == 'minimal', got %q", ps.CharacterVoices["jiang_ci"].NarrativeVoice)
	}
	t.Logf("✅ prose_style.json: %d global_rules (object-shaped), %d chapter_forbidden, %d character_voices",
		len(ps.GlobalRules), len(ps.ChapterForbidden), len(ps.CharacterVoices))
}

func TestLoadProseStyle_V1FlatDir(t *testing.T) {
	dir := t.TempDir()
	// v1 flat shape must also use object-shaped global_rules for compatibility.
	proseStyleJSON := `{
		"global_rules": [
			{"constraint_id": "test", "description": "不写药名", "priority": "high"}
		],
		"chapter_forbidden": {"1": ["不解释"]},
		"character_voices": {"song_wan": {"name": "宋晚", "narrative_voice": "full"}}
	}`
	if err := os.WriteFile(filepath.Join(dir, "prose_style.json"), []byte(proseStyleJSON), 0644); err != nil {
		t.Fatal(err)
	}

	ps := LoadProseStyle(dir)
	if ps == nil {
		t.Fatal("expected non-nil ProseStyle")
	}
	if len(ps.GlobalRules) != 1 {
		t.Fatalf("expected 1 global_rule, got %d", len(ps.GlobalRules))
	}
	if ps.GlobalRules[0].Description != "不写药名" {
		t.Fatalf("expected description '不写药名', got %q", ps.GlobalRules[0].Description)
	}
	if ps.CharacterVoices["song_wan"].Name != "宋晚" {
		t.Fatalf("expected character voice for song_wan, got %+v", ps.CharacterVoices["song_wan"])
	}
	t.Logf("✅ v1 flat prose_style.json: loaded correctly")
}

func TestLoadProseStyle_V2PreferredOverV1(t *testing.T) {
	dir := t.TempDir()
	// Create v1
	v1JSON := `{"global_rules":[{"constraint_id":"a","description":"v1_rule","priority":"low"}]}`
	if err := os.WriteFile(filepath.Join(dir, "prose_style.json"), []byte(v1JSON), 0644); err != nil {
		t.Fatal(err)
	}
	// Create v2 (should be preferred)
	packsDir := filepath.Join(dir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}
	v2JSON := `{"global_rules":[{"constraint_id":"b","description":"v2_rule","priority":"high"}]}`
	if err := os.WriteFile(filepath.Join(packsDir, "prose_style.json"), []byte(v2JSON), 0644); err != nil {
		t.Fatal(err)
	}

	ps := LoadProseStyle(dir)
	if ps == nil {
		t.Fatal("expected non-nil ProseStyle")
	}
	if len(ps.GlobalRules) != 1 || ps.GlobalRules[0].Description != "v2_rule" {
		t.Fatalf("expected v2_rule, got %+v", ps.GlobalRules)
	}
	t.Logf("✅ v2 preferred over v1: global_rule=%s", ps.GlobalRules[0].Description)
}

func TestLoadProseStyle_MissingDegrades(t *testing.T) {
	dir := t.TempDir()
	ps := LoadProseStyle(dir)
	if ps != nil {
		t.Fatal("expected nil when prose_style.json is missing")
	}
	t.Logf("✅ missing prose_style.json degrades gracefully: nil returned")
}

func TestLoadProseStyle_EmptyDataDir(t *testing.T) {
	ps := LoadProseStyle("")
	if ps != nil {
		t.Fatal("expected nil when dataDir is empty")
	}
	t.Logf("✅ empty dataDir returns nil")
}

func TestLoadProseStyle_InvalidJSONDegrades(t *testing.T) {
	dir := t.TempDir()
	packsDir := filepath.Join(dir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Write invalid JSON
	if err := os.WriteFile(filepath.Join(packsDir, "prose_style.json"), []byte("{invalid}"), 0644); err != nil {
		t.Fatal(err)
	}

	ps := LoadProseStyle(dir)
	if ps != nil {
		t.Fatal("expected nil when prose_style.json has invalid JSON")
	}
	t.Logf("✅ invalid prose_style.json degrades gracefully: nil returned")
}

func realZhongyaoweiCompiledDir(t *testing.T) string {
	t.Helper()

	candidates := []string{}
	if envDir := os.Getenv("ZHONGYAOWEI_COMPILED_DIR"); envDir != "" {
		candidates = append(candidates, envDir)
	}
	candidates = append(candidates,
		filepath.Clean("../novel-framework/instances/zhongyaowei/compiled"),
		"/Users/xuyao/Projects/active/ai/novel-framework/instances/zhongyaowei/compiled",
		filepath.Clean("../setting-compiler/compiled/zhongyaowei"),
		"/Users/xuyao/Projects/active/ai/setting-compiler/compiled/zhongyaowei",
	)

	for _, dir := range candidates {
		prosePath := filepath.Join(dir, "packs", "novel", "prose_style.json")
		if info, err := os.Stat(prosePath); err == nil && !info.IsDir() {
			return dir
		}
	}

	t.Skip("real zhongyaowei compiled prose_style.json not found; set ZHONGYAOWEI_COMPILED_DIR to enable cross-repo smoke")
	return ""
}

// ── QualityContract tests ──────────────────────────────────────────

func TestLoadQualityContract_V2QualityDir(t *testing.T) {
	dir := t.TempDir()
	qualityDir := filepath.Join(dir, "quality")
	if err := os.MkdirAll(qualityDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Write a real-shaped quality_contract.json matching the compiled output
	contractJSON := `{
		"schema_version": "quality_contract_v0.2",
		"world_id": "zhongyaowei",
		"profile_id": "literary_emotional",
		"world_depth": "standard",
		"rules": [
			{
				"rule_id": "novel_constraint_compliance",
				"owner": "pack",
				"rule_type": "soft_heuristic",
				"severity": "error",
				"profile_scope": "literary_emotional",
				"description": "章节正文不应违反 Novel Pack 的显式约束。",
				"source": "packs/novel/chapters",
				"legacy_ref": "constraint_compliance"
			},
			{
				"rule_id": "novel_beat_alignment",
				"owner": "pack",
				"rule_type": "soft_heuristic",
				"severity": "warning",
				"profile_scope": "literary_emotional",
				"description": "章节情绪和节奏应匹配 beat_plan。",
				"source": "packs/novel/beat_plan",
				"legacy_ref": "beat_type"
			}
		],
		"legacy_contracts": {
			"world_contract": {
				"schema_version": "world_contract_v0.1",
				"world_id": "zhongyaowei"
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(qualityDir, "quality_contract.json"), []byte(contractJSON), 0644); err != nil {
		t.Fatal(err)
	}

	qc := LoadQualityContract(dir)
	if qc == nil {
		t.Fatal("expected non-nil QualityContract from v2 quality/ dir")
	}
	if qc.SchemaVersion != "quality_contract_v0.2" {
		t.Fatalf("expected schema_version quality_contract_v0.2, got %s", qc.SchemaVersion)
	}
	if qc.WorldID != "zhongyaowei" {
		t.Fatalf("expected world_id zhongyaowei, got %s", qc.WorldID)
	}
	if qc.ProfileID != "literary_emotional" {
		t.Fatalf("expected profile_id literary_emotional, got %s", qc.ProfileID)
	}
	if len(qc.Rules) != 2 {
		t.Fatalf("expected 2 rules, got %d", len(qc.Rules))
	}
	if qc.Rules[0].RuleID != "novel_constraint_compliance" {
		t.Fatalf("expected rule_id novel_constraint_compliance, got %s", qc.Rules[0].RuleID)
	}
	if qc.Rules[0].Description != "章节正文不应违反 Novel Pack 的显式约束。" {
		t.Fatalf("description mismatch: %s", qc.Rules[0].Description)
	}
	if qc.Rules[0].LegacyRef != "constraint_compliance" {
		t.Fatalf("expected legacy_ref constraint_compliance, got %s", qc.Rules[0].LegacyRef)
	}
	if qc.Rules[1].RuleID != "novel_beat_alignment" {
		t.Fatalf("expected rule_id novel_beat_alignment, got %s", qc.Rules[1].RuleID)
	}
	if qc.Rules[1].LegacyRef != "beat_type" {
		t.Fatalf("expected legacy_ref beat_type, got %s", qc.Rules[1].LegacyRef)
	}
	if qc.LegacyContracts == nil {
		t.Fatal("expected non-nil legacy_contracts")
	}
	t.Logf("✅ v2 quality/quality_contract.json: %d rules, schema=%s, world=%s, profile=%s",
		len(qc.Rules), qc.SchemaVersion, qc.WorldID, qc.ProfileID)
}

func TestLoadQualityContract_LegacyFlatDir(t *testing.T) {
	dir := t.TempDir()
	contractJSON := `{
		"schema_version": "quality_contract_v0.1",
		"world_id": "test_world",
		"rules": [
			{
				"rule_id": "test_rule",
				"owner": "pack",
				"rule_type": "hard_invariant",
				"severity": "blocker",
				"profile_scope": "shared",
				"description": "Test description.",
				"source": "test"
			}
		]
	}`
	if err := os.WriteFile(filepath.Join(dir, "quality_contract.json"), []byte(contractJSON), 0644); err != nil {
		t.Fatal(err)
	}

	qc := LoadQualityContract(dir)
	if qc == nil {
		t.Fatal("expected non-nil QualityContract from legacy flat dir")
	}
	if qc.SchemaVersion != "quality_contract_v0.1" {
		t.Fatalf("expected schema_version quality_contract_v0.1, got %s", qc.SchemaVersion)
	}
	if len(qc.Rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(qc.Rules))
	}
	if qc.Rules[0].RuleID != "test_rule" {
		t.Fatalf("expected rule_id test_rule, got %s", qc.Rules[0].RuleID)
	}
	t.Logf("✅ legacy flat quality_contract.json: %d rules, schema=%s", len(qc.Rules), qc.SchemaVersion)
}

func TestLoadQualityContract_V2PreferredOverV1(t *testing.T) {
	dir := t.TempDir()
	// Create v1 (should be ignored when v2 exists)
	v1JSON := `{"schema_version":"v1","world_id":"v1_world","rules":[]}`
	if err := os.WriteFile(filepath.Join(dir, "quality_contract.json"), []byte(v1JSON), 0644); err != nil {
		t.Fatal(err)
	}
	// Create v2 (should be preferred)
	qualityDir := filepath.Join(dir, "quality")
	if err := os.MkdirAll(qualityDir, 0755); err != nil {
		t.Fatal(err)
	}
	v2JSON := `{"schema_version":"v2","world_id":"v2_world","rules":[]}`
	if err := os.WriteFile(filepath.Join(qualityDir, "quality_contract.json"), []byte(v2JSON), 0644); err != nil {
		t.Fatal(err)
	}

	qc := LoadQualityContract(dir)
	if qc == nil {
		t.Fatal("expected non-nil QualityContract")
	}
	if qc.SchemaVersion != "v2" {
		t.Fatalf("expected v2 schema, got %s (v2 should be preferred over v1)", qc.SchemaVersion)
	}
	if qc.WorldID != "v2_world" {
		t.Fatalf("expected v2_world, got %s", qc.WorldID)
	}
	t.Logf("✅ v2 quality/quality_contract.json preferred over v1 flat")
}

func TestLoadQualityContract_MissingDegrades(t *testing.T) {
	dir := t.TempDir()
	qc := LoadQualityContract(dir)
	if qc != nil {
		t.Fatal("expected nil when quality_contract.json is missing")
	}
	t.Logf("✅ missing quality_contract.json degrades gracefully: nil returned")
}

func TestLoadQualityContract_EmptyDataDir(t *testing.T) {
	qc := LoadQualityContract("")
	if qc != nil {
		t.Fatal("expected nil when dataDir is empty")
	}
	t.Logf("✅ empty dataDir returns nil")
}

func TestLoadQualityContract_InvalidJSONDegrades(t *testing.T) {
	dir := t.TempDir()
	qualityDir := filepath.Join(dir, "quality")
	if err := os.MkdirAll(qualityDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qualityDir, "quality_contract.json"), []byte("{invalid}"), 0644); err != nil {
		t.Fatal(err)
	}

	qc := LoadQualityContract(dir)
	if qc != nil {
		t.Fatal("expected nil when quality_contract.json has invalid JSON")
	}
	t.Logf("✅ invalid quality_contract.json degrades gracefully: nil returned")
}

func realQualityContractCompiledDir(t *testing.T) string {
	t.Helper()

	candidates := []string{}
	if envDir := os.Getenv("ZHONGYAOWEI_COMPILED_DIR"); envDir != "" {
		candidates = append(candidates, envDir)
	}
	candidates = append(candidates,
		filepath.Clean("../novel-framework/instances/zhongyaowei/compiled"),
		"/Users/xuyao/Projects/active/ai/novel-framework/instances/zhongyaowei/compiled",
	)

	for _, dir := range candidates {
		qcPath := filepath.Join(dir, "quality", "quality_contract.json")
		if info, err := os.Stat(qcPath); err == nil && !info.IsDir() {
			return dir
		}
	}

	t.Skip("real zhongyaowei compiled quality_contract.json not found; set ZHONGYAOWEI_COMPILED_DIR to enable cross-repo smoke")
	return ""
}

func TestLoadQualityContract_RealCompiledDir(t *testing.T) {
	compiledDir := realQualityContractCompiledDir(t)
	qc := LoadQualityContract(compiledDir)
	if qc == nil {
		t.Fatal("LoadQualityContract returned nil for real compiled directory -- struct may not match JSON shape")
	}
	if len(qc.Rules) == 0 {
		t.Fatal("expected at least 1 rule in real compiled quality_contract.json")
	}
	if len(qc.Rules) < 10 {
		t.Fatalf("expected at least 10 rules in real compiled quality_contract.json, got %d", len(qc.Rules))
	}
	if qc.SchemaVersion == "" {
		t.Fatal("schema_version is empty")
	}
	if qc.WorldID == "" {
		t.Fatal("world_id is empty")
	}
	// Verify specific rules exist
	hasConstraintCompliance := false
	hasBeatAlignment := false
	hasKeyDetailsCoverage := false
	hasPromiseStatus := false
	for _, rule := range qc.Rules {
		switch rule.RuleID {
		case "novel_constraint_compliance":
			hasConstraintCompliance = true
			if rule.LegacyRef != "constraint_compliance" {
				t.Fatalf("novel_constraint_compliance legacy_ref should be constraint_compliance, got %s", rule.LegacyRef)
			}
		case "novel_beat_alignment":
			hasBeatAlignment = true
			if rule.LegacyRef != "beat_type" {
				t.Fatalf("novel_beat_alignment legacy_ref should be beat_type, got %s", rule.LegacyRef)
			}
		case "novel_key_details_coverage":
			hasKeyDetailsCoverage = true
			if rule.LegacyRef != "key_details_coverage" {
				t.Fatalf("novel_key_details_coverage legacy_ref should be key_details_coverage, got %s", rule.LegacyRef)
			}
		case "novel_promise_status":
			hasPromiseStatus = true
		}
	}
	if !hasConstraintCompliance {
		t.Fatal("expected novel_constraint_compliance rule in real compiled file")
	}
	if !hasBeatAlignment {
		t.Fatal("expected novel_beat_alignment rule in real compiled file")
	}
	if !hasKeyDetailsCoverage {
		t.Fatal("expected novel_key_details_coverage rule in real compiled file")
	}
	if !hasPromiseStatus {
		t.Fatal("expected novel_promise_status rule in real compiled file")
	}
	// Verify legacy_contracts
	if qc.LegacyContracts == nil {
		t.Fatal("expected non-nil legacy_contracts in real compiled file")
	}
	if _, ok := qc.LegacyContracts["world_contract"]; !ok {
		t.Fatal("expected world_contract in legacy_contracts")
	}
	t.Logf("✅ real compiled quality_contract.json: %d rules, schema=%s, world=%s, profile=%s, depth=%s",
		len(qc.Rules), qc.SchemaVersion, qc.WorldID, qc.ProfileID, qc.WorldDepth)
	for _, rule := range qc.Rules {
		t.Logf("   rule: %s (owner=%s, type=%s, severity=%s, legacy_ref=%s)", rule.RuleID, rule.Owner, rule.RuleType, rule.Severity, rule.LegacyRef)
	}
}

func TestNewPluginWithConfig_AutoLoadsQualityContract(t *testing.T) {
	compiledDir := realQualityContractCompiledDir(t)
	p := NewPluginWithConfig(Config{
		NovelDataDir: compiledDir,
	})
	if p == nil {
		t.Fatal("expected non-nil Plugin")
	}
	if p.qualityContract == nil {
		t.Fatal("expected qualityContract to be auto-loaded from NovelDataDir")
	}
	if len(p.qualityContract.Rules) < 10 {
		t.Fatalf("expected at least 10 rules from real compiled dir, got %d", len(p.qualityContract.Rules))
	}
	t.Logf("✅ NewPluginWithConfig auto-loads quality_contract.json: %d rules", len(p.qualityContract.Rules))
}

func TestNewPluginWithConfig_ExplicitQualityContractPreferred(t *testing.T) {
	compiledDir := realQualityContractCompiledDir(t)
	explicitQC := &NovelQualityContract{
		SchemaVersion: "custom_v1",
		WorldID:       "custom_world",
		Rules: []NovelQualityContractRule{
			{RuleID: "custom_rule", Owner: "custom", RuleType: "hard_invariant", Severity: "blocker", Description: "Custom rule"},
		},
	}
	p := NewPluginWithConfig(Config{
		NovelDataDir:    compiledDir,
		QualityContract: explicitQC,
	})
	if p == nil {
		t.Fatal("expected non-nil Plugin")
	}
	if p.qualityContract == nil {
		t.Fatal("expected qualityContract to be set from config")
	}
	if p.qualityContract.SchemaVersion != "custom_v1" {
		t.Fatalf("expected custom_v1 schema, got %s (config should override file)", p.qualityContract.SchemaVersion)
	}
	if len(p.qualityContract.Rules) != 1 {
		t.Fatalf("expected 1 custom rule, got %d", len(p.qualityContract.Rules))
	}
	t.Logf("✅ explicit Config.QualityContract preferred over file: schema=%s, rules=%d", p.qualityContract.SchemaVersion, len(p.qualityContract.Rules))
}

func TestNewPluginWithConfig_NoConfigDegrades(t *testing.T) {
	// No NovelDataDir, no QualityContract config — should work without quality contract
	p := NewPluginWithConfig(Config{})
	if p == nil {
		t.Fatal("expected non-nil Plugin")
	}
	if p.qualityContract != nil {
		t.Fatal("expected nil qualityContract when not configured")
	}
	// Verify validators are still built correctly
	validators := p.buildValidators()
	if len(validators) == 0 {
		t.Fatal("expected at least some validators")
	}
	t.Logf("✅ no quality contract configured: %d validators, no crash", len(validators))
}

// ── Contract mapping helper tests ──────────────────────────────────

func TestMapValidatorToContractRules_StructuralMustHit(t *testing.T) {
	ruleIDs := MapValidatorToContractRules("structural_compliance", nil, "MustHitBeats coverage 40% below 60%")
	if len(ruleIDs) != 1 || ruleIDs[0] != "novel_key_details_coverage" {
		t.Fatalf("expected [novel_key_details_coverage], got %v", ruleIDs)
	}
	t.Logf("✅ structural_compliance MustHitBeats → novel_key_details_coverage")
}

func TestMapValidatorToContractRules_StructuralForbidden(t *testing.T) {
	ruleIDs := MapValidatorToContractRules("structural_compliance", nil, "forbidden move detected")
	if len(ruleIDs) != 1 || ruleIDs[0] != "novel_constraint_compliance" {
		t.Fatalf("expected [novel_constraint_compliance], got %v", ruleIDs)
	}
	t.Logf("✅ structural_compliance forbidden move → novel_constraint_compliance")
}

func TestMapValidatorToContractRules_BeatType(t *testing.T) {
	ruleIDs := MapValidatorToContractRules("beat_type", nil, "beat type: ch01 — beat=meeting, 1 issue")
	if len(ruleIDs) != 1 || ruleIDs[0] != "novel_beat_alignment" {
		t.Fatalf("expected [novel_beat_alignment], got %v", ruleIDs)
	}
	t.Logf("✅ beat_type → novel_beat_alignment")
}

func TestMapValidatorToContractRules_WorldEngineEpistemic(t *testing.T) {
	ruleIDs := MapValidatorToContractRules("world_engine_epistemic", nil, "epistemic violation: forbidden fact")
	if len(ruleIDs) != 1 || ruleIDs[0] != "world_epistemic_no_leak" {
		t.Fatalf("expected [world_epistemic_no_leak], got %v", ruleIDs)
	}
	t.Logf("✅ world_engine_epistemic → world_epistemic_no_leak")
}

func TestMapValidatorToContractRules_CausalChain(t *testing.T) {
	ruleIDs := MapValidatorToContractRules("causal_chain", nil, "causal_chain_score 0.5 below 0.8")
	if len(ruleIDs) != 1 || ruleIDs[0] != "world_state_consistency" {
		t.Fatalf("expected [world_state_consistency], got %v", ruleIDs)
	}
	t.Logf("✅ causal_chain → world_state_consistency")
}

func TestMapValidatorToContractRules_WorldRulesEpistemic(t *testing.T) {
	ruleIDs := MapValidatorToContractRules("world_rules_compliance", nil, "forbidden fact leak detected")
	if len(ruleIDs) < 1 {
		t.Fatal("expected at least 1 rule ID for world_rules_compliance epistemic")
	}
	if ruleIDs[0] != "world_epistemic_no_leak" {
		t.Fatalf("expected world_epistemic_no_leak as first rule, got %v", ruleIDs)
	}
	t.Logf("✅ world_rules_compliance epistemic → world_epistemic_no_leak")
}

func TestMapValidatorToContractRules_UnknownValidator(t *testing.T) {
	ruleIDs := MapValidatorToContractRules("character_consistency", nil, "some error")
	if len(ruleIDs) != 0 {
		t.Fatalf("expected no mapping for unknown validator, got %v", ruleIDs)
	}
	t.Logf("✅ unknown validator returns nil mapping")
}

func TestMapValidatorToContractRules_IssuesDrivenMustHit(t *testing.T) {
	// Simulate the real structuralComplianceValidator output: generic message
	// with specific issues in Details["issues"].
	details := map[string]interface{}{
		"issues": []string{
			"MustHitBeats coverage 40% below 60% (2/5 beats found)",
		},
	}
	ruleIDs := MapValidatorToContractRules("structural_compliance", details, "structural compliance: ch06 — 1 issues")
	if len(ruleIDs) != 1 || ruleIDs[0] != "novel_key_details_coverage" {
		t.Fatalf("expected [novel_key_details_coverage] from details-driven lookup, got %v", ruleIDs)
	}
	t.Logf("✅ structural_compliance details[issues]=MustHitBeats → novel_key_details_coverage")
}

func TestMapValidatorToContractRules_IssuesDrivenForbidden(t *testing.T) {
	// Simulate the real structuralComplianceValidator output: generic message
	// with forbidden move in Details["issues"].
	details := map[string]interface{}{
		"issues": []string{
			"forbidden move detected: \"不揭示写信人；不让宋晚理解'这是给我的'\"",
		},
	}
	ruleIDs := MapValidatorToContractRules("structural_compliance", details, "structural compliance: ch06 — 1 issues")
	if len(ruleIDs) != 1 || ruleIDs[0] != "novel_constraint_compliance" {
		t.Fatalf("expected [novel_constraint_compliance] from details-driven lookup for forbidden move, got %v", ruleIDs)
	}
	t.Logf("✅ structural_compliance details[issues]=forbidden move → novel_constraint_compliance")
}

func TestMapValidatorToContractRules_ViolationsDriven(t *testing.T) {
	// Simulate world_rules_compliance output with violations in Details["violations"].
	details := map[string]interface{}{
		"violations": []string{
			"epistemic boundary: POV character knows forbidden fact",
		},
	}
	ruleIDs := MapValidatorToContractRules("world_rules_compliance", details, "world rules compliance: ch06 — 1 issues")
	if len(ruleIDs) == 0 {
		t.Fatal("expected at least 1 rule ID for world_rules_compliance with epistemic violation in details")
	}
	if ruleIDs[0] != "world_epistemic_no_leak" {
		t.Fatalf("expected world_epistemic_no_leak as first rule, got %v", ruleIDs)
	}
	t.Logf("✅ world_rules_compliance details[violations]=epistemic → world_epistemic_no_leak")
}

func TestMapValidatorToContractRules_WarningsDriven(t *testing.T) {
	// Simulate beat_type output with warnings in Details["warnings"].
	details := map[string]interface{}{
		"warnings": []string{
			"BeatType 'meeting': expected keywords coverage 25% below 30%",
		},
	}
	ruleIDs := MapValidatorToContractRules("beat_type", details, "beat type: ch01 — beat=meeting, 1 issues")
	if len(ruleIDs) != 1 || ruleIDs[0] != "novel_beat_alignment" {
		t.Fatalf("expected [novel_beat_alignment] from warnings-driven lookup, got %v", ruleIDs)
	}
	t.Logf("✅ beat_type details[warnings] → novel_beat_alignment")
}

func TestMapValidatorToContractRules_GenericMessageNoDetails(t *testing.T) {
	// When neither message nor details contain recognizable patterns, no mapping.
	details := map[string]interface{}{
		"issues": []string{
			"chapter goal may not be met: some goal",
		},
	}
	ruleIDs := MapValidatorToContractRules("structural_compliance", details, "structural compliance: ch06 — 1 issues")
	if len(ruleIDs) != 0 {
		t.Fatalf("expected no mapping for chapter-goal-only issues (no MustHitBeats or forbidden move), got %v", ruleIDs)
	}
	t.Logf("✅ structural_compliance with chapter_goal issue only returns no mapping")
}

// ── Contract violation feedback tests ──────────────────────────────

func TestBuildContractViolationFeedback(t *testing.T) {
	details := map[string]interface{}{
		"contract_rule_ids": []string{"novel_constraint_compliance"},
		"contract_rules": []map[string]interface{}{
			{
				"rule_id":     "novel_constraint_compliance",
				"description": "章节正文不应违反 Novel Pack 的显式约束。",
				"severity":    "error",
				"legacy_ref":  "constraint_compliance",
				"source":      "packs/novel/chapters",
			},
		},
		"quality_contract_schema_version": "quality_contract_v0.2",
	}
	output := quality.ValidationOutput{
		Passed:  false,
		Score:   50,
		Message: "forbidden move detected",
		Details: details,
	}

	fb := BuildContractViolationFeedback(output)
	if fb == "" {
		t.Fatal("expected non-empty contract violation feedback")
	}
	if !strings.Contains(fb, "违反契约") {
		t.Fatalf("expected '违反契约' in feedback, got: %s", fb)
	}
	if !strings.Contains(fb, "novel_constraint_compliance") {
		t.Fatalf("expected rule_id in feedback, got: %s", fb)
	}
	if !strings.Contains(fb, "章节正文不应违反 Novel Pack 的显式约束") {
		t.Fatalf("expected description in feedback, got: %s", fb)
	}
	t.Logf("✅ contract violation feedback: %s", fb)
}

func TestBuildContractViolationFeedback_EmptyWhenNoContract(t *testing.T) {
	output := quality.ValidationOutput{
		Passed:  false,
		Score:   50,
		Message: "forbidden move detected",
		Details: map[string]interface{}{},
	}
	fb := BuildContractViolationFeedback(output)
	if fb != "" {
		t.Fatalf("expected empty feedback when no contract details, got: %s", fb)
	}
	t.Logf("✅ empty feedback when no contract rules attached")
}

// ── Real-path contractAwareValidator tests ──────────────────────────────

// TestContractAware_StructuralForbiddenMoves exercises the real path where
// contractAwareValidator wraps structuralComplianceValidator, chapter text
// triggers a forbidden move, and the validation output carries contract_rule_ids
// that include novel_constraint_compliance.
func TestContractAware_StructuralForbiddenMoves(t *testing.T) {
	// Build a Plugin with a quality contract and chapter definitions that
	// include a forbidden move for ch06. The forbidden move keyword must be
	// a substring of the chapter text for extractKeyword to detect it.
	qc := &NovelQualityContract{
		SchemaVersion: "test_v1",
		Rules: []NovelQualityContractRule{
			{RuleID: "novel_key_details_coverage"},
			{RuleID: "novel_constraint_compliance"},
			{RuleID: "novel_beat_alignment"},
			{RuleID: "world_epistemic_no_leak"},
		},
	}
	// Use ch01, chapterNum must be within chaptersDef range.
	chaptersDef := []ChapterDef{
		{Number: 1, Title: "两个保温杯", KeyDetails: []string{"保温杯", "药味"}, Constraints: []string{"主动表白"}, BeatType: "meeting"},
	}
	p := &Plugin{
		qualityContract: qc,
		chapterNum:      1,
		chapterText:     "她打开保温杯喝了一口。江辞看着她，终于主动表白说出了心里话。",
		chaptersDef:     chaptersDef,
		chapters:        make([]string, 6),
	}
	p.keyDetailTracker = NewCrossChapterKeyDetailTracker()
	p.chapterText = "她打开信封，看到里面有一张信纸。江辞看着她，终于主动表白说出了心里话。"

	// Wrap structuralComplianceValidator with contractAwareValidator
	wrapped := &contractAwareValidator{
		inner: &structuralComplianceValidator{p: p},
		p:     p,
	}

	out, err := wrapped.Validate(nil, quality.ValidationInput{})
	if err != nil {
		t.Fatalf("Validate failed: %v", err)
	}
	if out.Passed {
		t.Fatal("expected structural compliance to fail due to forbidden move '主动表白'")
	}
	if out.Details == nil {
		t.Fatal("expected non-nil Details")
	}
	ruleIDs := extractStringSlice(out.Details, "contract_rule_ids")
	if len(ruleIDs) == 0 {
		t.Fatalf("expected contract_rule_ids in Details, got message=%q details=%v", out.Message, out.Details)
	}

	hasConstraint := false
	for _, id := range ruleIDs {
		if id == "novel_constraint_compliance" {
			hasConstraint = true
			break
		}
	}
	if !hasConstraint {
		t.Fatalf("expected novel_constraint_compliance in contract_rule_ids, got %v", ruleIDs)
	}
	t.Logf("✅ contractAware[structural_compliance] forbidden move → contract_rule_ids=%v", ruleIDs)
}

// TestContractAware_StructuralMustHitBeats exercises the real path where
// contractAwareValidator wraps structuralComplianceValidator, chapter text
// fails MustHitBeats coverage, and the output carries novel_key_details_coverage.
func TestContractAware_StructuralMustHitBeats(t *testing.T) {
	qc := &NovelQualityContract{
		SchemaVersion: "test_v1",
		Rules: []NovelQualityContractRule{
			{RuleID: "novel_key_details_coverage"},
			{RuleID: "novel_constraint_compliance"},
		},
	}
	chaptersDef := []ChapterDef{
		{Number: 1, Title: "两个保温杯", KeyDetails: []string{"白色信封没有落款", "信纸折法清楚对折两次", "背面极短闪现"}, Constraints: []string{"不解释"}, BeatType: "meeting"},
	}
	// Text that fails MustHitBeats because it doesn't mention the required key details
	p := &Plugin{
		qualityContract: qc,
		chapterNum:      1,
		chapterText:     "她看着窗外的梧桐树，喝了一口保温杯里的温水。阳光很好，房间里弥漫着淡淡的中药味。",
		chaptersDef:     chaptersDef,
		chapters:        make([]string, 6),
	}
	p.keyDetailTracker = NewCrossChapterKeyDetailTracker()

	wrapped := &contractAwareValidator{
		inner: &structuralComplianceValidator{p: p},
		p:     p,
	}

	out, err := wrapped.Validate(nil, quality.ValidationInput{})
	if err != nil {
		t.Fatalf("Validate failed: %v", err)
	}
	if out.Passed {
		t.Fatal("expected structural compliance to fail due to MustHitBeats coverage")
	}
	if out.Details == nil {
		t.Fatal("expected non-nil Details")
	}
	ruleIDs := extractStringSlice(out.Details, "contract_rule_ids")
	t.Logf("Message: %q", out.Message)
	t.Logf("contract_rule_ids: %v", ruleIDs)

	hasCoverage := false
	for _, id := range ruleIDs {
		if id == "novel_key_details_coverage" {
			hasCoverage = true
			break
		}
	}
	if !hasCoverage {
		t.Fatalf("expected novel_key_details_coverage in contract_rule_ids, got %v", ruleIDs)
	}
	t.Logf("✅ contractAware[structural_compliance] MustHitBeats failure → contract_rule_ids=%v", ruleIDs)
}

// TestContractAware_BeatType exercises the real path where contractAwareValidator
// wraps beatTypeValidator and the output carries novel_beat_alignment.
func TestContractAware_BeatType(t *testing.T) {
	qc := &NovelQualityContract{
		SchemaVersion: "test_v1",
		Rules: []NovelQualityContractRule{
			{RuleID: "novel_beat_alignment"},
		},
	}
	chaptersDef := []ChapterDef{
		{Number: 1, Title: "两个保温杯", KeyDetails: []string{"保温杯", "药味"}, Constraints: []string{"不直接解释"}, BeatType: "meeting", MonoNoAware: "两个保温杯放在桌上，一个温热，一个已经凉了。"},
	}
	// Text that fails beat_type validation because it has no meeting keywords
	p := &Plugin{
		qualityContract: qc,
		chapterNum:      1,
		chapterText:     "今天天气很好，她去了超市买菜，然后回家做饭。",
		chaptersDef:     chaptersDef,
	}
	p.keyDetailTracker = NewCrossChapterKeyDetailTracker()

	wrapped := &contractAwareValidator{
		inner: &beatTypeValidator{p: p},
		p:     p,
	}

	out, err := wrapped.Validate(nil, quality.ValidationInput{})
	if err != nil {
		t.Fatalf("Validate failed: %v", err)
	}
	if out.Passed {
		t.Fatal("expected beat_type validation to fail (no meeting keywords in text)")
	}
	if out.Details == nil {
		t.Fatal("expected non-nil Details")
	}
	ruleIDs := extractStringSlice(out.Details, "contract_rule_ids")
	if len(ruleIDs) == 0 {
		t.Fatalf("expected contract_rule_ids in beat_type failure, got message=%q details=%v", out.Message, out.Details)
	}
	hasBeat := false
	for _, id := range ruleIDs {
		if id == "novel_beat_alignment" {
			hasBeat = true
			break
		}
	}
	if !hasBeat {
		t.Fatalf("expected novel_beat_alignment in contract_rule_ids, got %v", ruleIDs)
	}
	t.Logf("✅ contractAware[beat_type] → contract_rule_ids=%v", ruleIDs)
}

func TestQualityContractSummary_UnmappedIsStatic(t *testing.T) {
	// UnmappedRules should be determined by static mapping coverage, NOT
	// by which rules happened to not fail in this validation run.
	qc := &NovelQualityContract{
		SchemaVersion: "test_v1",
		Rules: []NovelQualityContractRule{
			{RuleID: "novel_key_details_coverage"},
			{RuleID: "world_epistemic_no_leak"},
			{RuleID: "aesthetic_delayed_impact"},
			{RuleID: "novel_promise_status"},
			{RuleID: "odyssey_artifact_complete"},
		},
	}
	p := &Plugin{qualityContract: qc}

	results := []quality.ValidationOutput{
		{
			Passed:  false,
			Score:   50,
			Message: "MustHitBeats coverage low",
			Details: map[string]interface{}{
				"contract_rule_ids": []string{"novel_key_details_coverage"},
			},
		},
	}

	summary := p.BuildQualityContractSummary(results)
	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
	if !summary.Loaded {
		t.Fatal("expected Loaded=true")
	}
	if summary.RuleCount != 5 {
		t.Fatalf("expected 5 rules, got %d", summary.RuleCount)
	}
	// MappedFailureCount should be 1 (only novel_key_details_coverage has a failure)
	if summary.MappedFailureCount != 1 {
		t.Fatalf("expected 1 mapped failure (novel_key_details_coverage in results), got %d", summary.MappedFailureCount)
	}

	// UnmappedRules should include rules not in the static mapping:
	// aesthetic_delayed_impact, odyssey_artifact_complete, novel_promise_status (reporting only)
	// novel_key_details_coverage and world_epistemic_no_leak are covered by static mapping,
	// so they should NOT appear in UnmappedRules even though world_epistemic_no_leak had no failure.
	t.Logf("UnmappedRules = %v", summary.UnmappedRules)

	// Check that aesthetic_delayed_impact IS unmapped (no static mapping)
	hasAesthetic := false
	for _, r := range summary.UnmappedRules {
		if strings.Contains(r, "aesthetic_delayed_impact") {
			hasAesthetic = true
			break
		}
	}
	if !hasAesthetic {
		t.Fatal("expected aesthetic_delayed_impact in unmapped rules (no static mapping entry)")
	}

	// Check that odyssey_artifact_complete IS unmapped (no static mapping entry)
	hasOdyssey := false
	for _, r := range summary.UnmappedRules {
		if strings.Contains(r, "odyssey_artifact_complete") {
			hasOdyssey = true
			break
		}
	}
	if !hasOdyssey {
		t.Fatal("expected odyssey_artifact_complete in unmapped rules (no static mapping entry)")
	}

	// Check that novel_promise_status IS unmapped (reporting only)
	hasPromise := false
	for _, r := range summary.UnmappedRules {
		if strings.Contains(r, "novel_promise_status") {
			hasPromise = true
			break
		}
	}
	if !hasPromise {
		t.Fatal("expected novel_promise_status in unmapped rules (reporting only)")
	}

	// Check that novel_key_details_coverage is NOT in unmapped (covered by static mapping)
	for _, r := range summary.UnmappedRules {
		if r == "novel_key_details_coverage" {
			t.Fatal("novel_key_details_coverage should NOT be in unmapped rules — it has a static mapping entry")
		}
	}

	// Check that world_epistemic_no_leak is NOT in unmapped (covered by static mapping)
	for _, r := range summary.UnmappedRules {
		if r == "world_epistemic_no_leak" {
			t.Fatal("world_epistemic_no_leak should NOT be in unmapped rules — it has a static mapping entry")
		}
	}

	t.Logf("✅ QualityContractSummary: static unmapped detection works correctly")
}

func TestQualityContractSummary_NilContract(t *testing.T) {
	p := &Plugin{qualityContract: nil}
	summary := p.BuildQualityContractSummary(nil)
	if summary == nil {
		t.Fatal("expected non-nil summary even with nil contract")
	}
	if summary.Loaded {
		t.Fatal("expected Loaded=false when contract is nil")
	}
	t.Logf("✅ nil contract summary: loaded=%v", summary.Loaded)
}

func TestQualityContractSummary_OnlyResultsBasedFailure(t *testing.T) {
	// Even when only one rule maps from results, unmapped should be
	// based on static mapping, not on which rules had no failures.
	qc := &NovelQualityContract{
		SchemaVersion: "test_v1",
		Rules: []NovelQualityContractRule{
			{RuleID: "novel_key_details_coverage"},
			{RuleID: "novel_beat_alignment"},     // covered by static mapping
			{RuleID: "aesthetic_delayed_impact"}, // NOT covered by static mapping
		},
	}
	p := &Plugin{qualityContract: qc}

	results := []quality.ValidationOutput{
		{
			Passed:  false,
			Score:   50,
			Message: "MustHitBeats coverage low",
			Details: map[string]interface{}{
				"contract_rule_ids": []string{"novel_key_details_coverage"},
			},
		},
	}

	summary := p.BuildQualityContractSummary(results)
	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
	if summary.MappedFailureCount != 1 {
		t.Fatalf("expected 1 mapped failure (novel_key_details_coverage), got %d", summary.MappedFailureCount)
	}

	// novel_beat_alignment is covered by static mapping but had no failure
	// → should NOT appear in unmapped
	for _, r := range summary.UnmappedRules {
		if r == "novel_beat_alignment" {
			t.Fatal("novel_beat_alignment should NOT be in unmapped — it has a static mapping entry")
		}
	}

	// aesthetic_delayed_impact has no static mapping
	hasAesthetic := false
	for _, r := range summary.UnmappedRules {
		if strings.Contains(r, "aesthetic_delayed_impact") {
			hasAesthetic = true
			break
		}
	}
	if !hasAesthetic {
		t.Fatal("expected aesthetic_delayed_impact in unmapped (no static mapping)")
	}

	t.Logf("✅ QualityContractSummary: unmapped = static gap, mapped_failure = results-based, both correct")
}

func TestProseStyle_RealCompiledDir(t *testing.T) {
	compiledDir := realZhongyaoweiCompiledDir(t)
	ps := LoadProseStyle(compiledDir)
	if ps == nil {
		t.Fatal("LoadProseStyle returned nil for real compiled directory -- struct may not match JSON shape")
	}
	if len(ps.GlobalRules) == 0 {
		t.Fatal("expected at least 1 global_rule in real compiled prose_style.json")
	}
	if len(ps.CharacterVoices) == 0 {
		t.Fatal("expected at least 1 character_voice in real compiled prose_style.json")
	}
	// Verify first rule has object-shaped fields
	rule := ps.GlobalRules[0]
	if rule.Description == "" {
		t.Fatal("global rule has empty description -- struct may not match ProseGlobalRule")
	}
	if rule.ConstraintID == "" {
		t.Fatal("global rule has empty constraint_id -- struct may not match ProseGlobalRule")
	}
	// Verify character voices have Name and NarrativeVoice
	for key, cv := range ps.CharacterVoices {
		if cv.Name == "" {
			t.Fatalf("character_voice %q has empty Name", key)
		}
		if cv.NarrativeVoice == "" {
			t.Fatalf("character_voice %q has empty NarrativeVoice", key)
		}
	}
	t.Logf("✅ real compiled prose_style.json: %d global_rules, %d character_voices",
		len(ps.GlobalRules), len(ps.CharacterVoices))
	t.Logf("   first rule: [%s] %s", rule.Priority, rule.Description)
	for key, cv := range ps.CharacterVoices {
		t.Logf("   voice %q: %s (%s)", key, cv.Name, cv.NarrativeVoice)
	}
}

// ── PromisePlan tests ──────────────────────────────────────────

func TestLoadPromisePlan_V2PacksDir(t *testing.T) {
	dir := t.TempDir()
	packsDir := filepath.Join(dir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Write a real-shaped promise_plan.json matching the compiled output
	planJSON := `{
		"promises": [
			{
				"promise_id": "italy",
				"description": "信上说等我病好了跟你去意大利",
				"created_chapter": 6,
				"expected_resolution": 23,
				"promise_type": "plot",
				"weight": 0.85,
				"referents": ["信", "意大利"]
			}
		],
		"force_arcs": [
			{
				"force_id": "jiang_ci_fear",
				"name": "江辞的负担恐惧",
				"description": "核心信念'我会拖慢她'",
				"owner": "jiang_ci",
				"direction": "pulling",
				"resolution_chapter": 21,
				"resolve_type": "exhaust",
				"behaviors": [
					{"chapter": 8, "description": "她跑完八百米后退出她的生活"}
				]
			},
			{
				"force_id": "scent_bond",
				"name": "药味联结",
				"description": "中药味是距离的度量",
				"owner": ["song_wan", "jiang_ci"],
				"direction": "pulling",
				"resolution_chapter": 22,
				"resolve_type": "transform",
				"behaviors": []
			}
		]
	}`
	if err := os.WriteFile(filepath.Join(packsDir, "promise_plan.json"), []byte(planJSON), 0644); err != nil {
		t.Fatal(err)
	}

	plan := LoadPromisePlan(dir)
	if plan == nil {
		t.Fatal("expected non-nil PromisePlan")
	}
	if len(plan.Promises) != 1 {
		t.Fatalf("expected 1 promise, got %d", len(plan.Promises))
	}
	promise := plan.Promises[0]
	if promise.PromiseID != "italy" {
		t.Fatalf("expected promise_id=italy, got %s", promise.PromiseID)
	}
	if promise.Description != "信上说等我病好了跟你去意大利" {
		t.Fatalf("description mismatch: %s", promise.Description)
	}
	if promise.CreatedChapter != 6 {
		t.Fatalf("expected created_chapter=6, got %d", promise.CreatedChapter)
	}
	if promise.ExpectedResolution != 23 {
		t.Fatalf("expected expected_resolution=23, got %d", promise.ExpectedResolution)
	}
	if promise.PromiseType != "plot" {
		t.Fatalf("expected promise_type=plot, got %s", promise.PromiseType)
	}
	if promise.Weight != 0.85 {
		t.Fatalf("expected weight=0.85, got %f", promise.Weight)
	}
	if len(promise.Referents) != 2 || promise.Referents[0] != "信" || promise.Referents[1] != "意大利" {
		t.Fatalf("referents mismatch: %v", promise.Referents)
	}

	if len(plan.ForceArcs) != 2 {
		t.Fatalf("expected 2 force_arcs, got %d", len(plan.ForceArcs))
	}

	// Test owner string variant
	arc0 := plan.ForceArcs[0]
	if arc0.ForceID != "jiang_ci_fear" {
		t.Fatalf("expected force_id=jiang_ci_fear, got %s", arc0.ForceID)
	}
	if len(arc0.OwnerIDs()) != 1 || arc0.OwnerIDs()[0] != "jiang_ci" {
		t.Fatalf("expected owner [jiang_ci], got %v", arc0.OwnerIDs())
	}
	if len(arc0.Behaviors) != 1 {
		t.Fatalf("expected 1 behavior, got %d", len(arc0.Behaviors))
	}
	if arc0.Behaviors[0].Chapter != 8 {
		t.Fatalf("expected behavior chapter=8, got %d", arc0.Behaviors[0].Chapter)
	}

	// Test owner array variant
	arc1 := plan.ForceArcs[1]
	if arc1.ForceID != "scent_bond" {
		t.Fatalf("expected force_id=scent_bond, got %s", arc1.ForceID)
	}
	if len(arc1.OwnerIDs()) != 2 || arc1.OwnerIDs()[0] != "song_wan" || arc1.OwnerIDs()[1] != "jiang_ci" {
		t.Fatalf("expected owner [song_wan, jiang_ci], got %v", arc1.OwnerIDs())
	}
	if len(arc1.Behaviors) != 0 {
		t.Fatalf("expected 0 behaviors for scent_bond, got %d", len(arc1.Behaviors))
	}

	t.Logf("✅ v2 packs/novel/promise_plan.json: %d promises, %d force_arcs, owner string and array both parsed correctly",
		len(plan.Promises), len(plan.ForceArcs))
}

func TestLoadPromisePlan_V1FlatDir(t *testing.T) {
	dir := t.TempDir()
	planJSON := `{
		"promises": [
			{
				"promise_id": "test",
				"description": "测试承诺",
				"created_chapter": 1,
				"expected_resolution": 5,
				"promise_type": "plot",
				"weight": 0.5,
				"referents": ["测试"]
			}
		],
		"force_arcs": []
	}`
	if err := os.WriteFile(filepath.Join(dir, "promise_plan.json"), []byte(planJSON), 0644); err != nil {
		t.Fatal(err)
	}

	plan := LoadPromisePlan(dir)
	if plan == nil {
		t.Fatal("expected non-nil PromisePlan from flat dir")
	}
	if len(plan.Promises) != 1 {
		t.Fatalf("expected 1 promise, got %d", len(plan.Promises))
	}
	if plan.Promises[0].PromiseID != "test" {
		t.Fatalf("expected promise_id=test, got %s", plan.Promises[0].PromiseID)
	}
	t.Logf("✅ v1 flat promise_plan.json: 1 promise loaded")
}

func TestLoadPromisePlan_V2PreferredOverV1(t *testing.T) {
	dir := t.TempDir()
	// Create v1 (should be ignored when v2 exists)
	v1JSON := `{"promises":[{"promise_id":"v1","description":"v1 desc","created_chapter":1,"expected_resolution":5,"promise_type":"plot","weight":0.5}],"force_arcs":[]}`
	if err := os.WriteFile(filepath.Join(dir, "promise_plan.json"), []byte(v1JSON), 0644); err != nil {
		t.Fatal(err)
	}
	// Create v2 (should be preferred)
	packsDir := filepath.Join(dir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}
	v2JSON := `{"promises":[{"promise_id":"v2","description":"v2 desc","created_chapter":2,"expected_resolution":10,"promise_type":"emotional","weight":0.9}],"force_arcs":[]}`
	if err := os.WriteFile(filepath.Join(packsDir, "promise_plan.json"), []byte(v2JSON), 0644); err != nil {
		t.Fatal(err)
	}

	plan := LoadPromisePlan(dir)
	if plan == nil {
		t.Fatal("expected non-nil PromisePlan")
	}
	if len(plan.Promises) != 1 || plan.Promises[0].PromiseID != "v2" {
		t.Fatalf("expected v2 promise, got %+v", plan.Promises)
	}
	t.Logf("✅ v2 packs/novel/promise_plan.json preferred over v1 flat")
}

func TestLoadPromisePlan_MissingDegrades(t *testing.T) {
	dir := t.TempDir()
	plan := LoadPromisePlan(dir)
	if plan != nil {
		t.Fatal("expected nil when promise_plan.json is missing")
	}
	t.Logf("✅ missing promise_plan.json degrades gracefully: nil returned")
}

func TestLoadPromisePlan_EmptyDataDir(t *testing.T) {
	plan := LoadPromisePlan("")
	if plan != nil {
		t.Fatal("expected nil when dataDir is empty")
	}
	t.Logf("✅ empty dataDir returns nil")
}

func TestLoadPromisePlan_InvalidJSONDegrades(t *testing.T) {
	dir := t.TempDir()
	packsDir := filepath.Join(dir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packsDir, "promise_plan.json"), []byte("{invalid}"), 0644); err != nil {
		t.Fatal(err)
	}

	plan := LoadPromisePlan(dir)
	if plan != nil {
		t.Fatal("expected nil when promise_plan.json has invalid JSON")
	}
	t.Logf("✅ invalid promise_plan.json degrades gracefully: nil returned")
}

func TestPromisePlan_OwnerStringAndArray(t *testing.T) {
	// Verify that both string and array owner fields are parsed correctly.
	jsonData := `{
		"promises": [],
		"force_arcs": [
			{
				"force_id": "single_owner",
				"name": "single",
				"description": "single owner test",
				"owner": "jiang_ci",
				"direction": "pulling",
				"resolution_chapter": 10,
				"resolve_type": "exhaust",
				"behaviors": []
			},
			{
				"force_id": "array_owner",
				"name": "array",
				"description": "array owner test",
				"owner": ["song_wan", "jiang_ci"],
				"direction": "pulling",
				"resolution_chapter": 20,
				"resolve_type": "transform",
				"behaviors": []
			}
		]
	}`
	var plan NovelPromisePlan
	if err := json.Unmarshal([]byte(jsonData), &plan); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(plan.ForceArcs) != 2 {
		t.Fatalf("expected 2 force_arcs, got %d", len(plan.ForceArcs))
	}

	// Single owner string
	fa0 := plan.ForceArcs[0]
	if len(fa0.OwnerIDs()) != 1 || fa0.OwnerIDs()[0] != "jiang_ci" {
		t.Fatalf("single owner: expected [jiang_ci], got %v", fa0.OwnerIDs())
	}

	// Array owner
	fa1 := plan.ForceArcs[1]
	if len(fa1.OwnerIDs()) != 2 || fa1.OwnerIDs()[0] != "song_wan" || fa1.OwnerIDs()[1] != "jiang_ci" {
		t.Fatalf("array owner: expected [song_wan, jiang_ci], got %v", fa1.OwnerIDs())
	}

	t.Logf("✅ owner string and array both parsed correctly: single=%v, array=%v", fa0.OwnerIDs(), fa1.OwnerIDs())
}

func TestPromisePlanSummary_Basic(t *testing.T) {
	// Build a Plugin with a promise plan
	plan := &NovelPromisePlan{
		Promises: []NovelPromise{
			{PromiseID: "italy", Description: "意大利", CreatedChapter: 6, ExpectedResolution: 23, PromiseType: "plot", Weight: 0.85},
			{PromiseID: "scent_milan", Description: "药味", CreatedChapter: 1, ExpectedResolution: 22, PromiseType: "emotional", Weight: 1.0},
			{PromiseID: "medicine_box", Description: "药盒", CreatedChapter: 19, ExpectedResolution: 24, PromiseType: "plot", Weight: 0.9},
			{PromiseID: "diary", Description: "日记本", CreatedChapter: 5, ExpectedResolution: 24, PromiseType: "symbolic", Weight: 0.75},
			{PromiseID: "broken_umbrella", Description: "伞", CreatedChapter: 2, ExpectedResolution: 21, PromiseType: "symbolic", Weight: 0.6},
		},
		ForceArcs: []NovelForceArc{
			{ForceID: "jiang_ci_fear", Name: "江辞的负担恐惧", Behaviors: []NovelForceBehavior{{Chapter: 8, Description: "b1"}, {Chapter: 19, Description: "b2"}}},
			{ForceID: "song_wan_silence", Name: "宋晚的不追问", Behaviors: []NovelForceBehavior{{Chapter: 18, Description: "b1"}}},
			{ForceID: "disease_jc", Name: "江辞的疾病恶化", Behaviors: []NovelForceBehavior{}},
			{ForceID: "economic_pressure", Name: "经济压力", Behaviors: []NovelForceBehavior{}},
		},
	}
	p := &Plugin{promisePlan: plan}

	summary := p.BuildPromisePlanSummary()
	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
	if !summary.Loaded {
		t.Fatal("expected Loaded=true")
	}
	if summary.PromiseCount != 5 {
		t.Fatalf("expected 5 promises, got %d", summary.PromiseCount)
	}
	if summary.ForceArcCount != 4 {
		t.Fatalf("expected 4 force_arcs, got %d", summary.ForceArcCount)
	}
	// High weight (>= 0.8): italy(0.85), scent_milan(1.0), medicine_box(0.9) = 3
	if summary.HighWeightPromiseCount != 3 {
		t.Fatalf("expected 3 high-weight promises, got %d", summary.HighWeightPromiseCount)
	}
	// Resolution chapters: 21, 22, 23, 24
	if len(summary.ResolutionChapters) != 4 {
		t.Fatalf("expected 4 resolution chapters, got %v", summary.ResolutionChapters)
	}
	if summary.ResolutionChapters[0] != 21 || summary.ResolutionChapters[3] != 24 {
		t.Fatalf("unexpected sorted resolution chapters: %v", summary.ResolutionChapters)
	}
	// High weight promises
	if len(summary.HighWeightPromises) != 3 {
		t.Fatalf("expected 3 high-weight promise entries, got %d", len(summary.HighWeightPromises))
	}
	// Force arcs with behaviors: 2 (jiang_ci_fear, song_wan_silence)
	if summary.ForceArcsWithBehaviors != 2 {
		t.Fatalf("expected 2 force_arcs with behaviors, got %d", summary.ForceArcsWithBehaviors)
	}
	// Force arcs without behaviors: 2 (disease_jc, economic_pressure)
	if len(summary.ForceArcsWithoutBehaviors) != 2 {
		t.Fatalf("expected 2 force_arcs without behaviors, got %v", summary.ForceArcsWithoutBehaviors)
	}
	if summary.ForceArcsWithoutBehaviors[0] != "disease_jc" {
		t.Fatalf("expected disease_jc first, got %v", summary.ForceArcsWithoutBehaviors)
	}
	t.Logf("✅ BuildPromisePlanSummary: loaded=%v, promises=%d, force_arcs=%d, high_weight=%d, resolution_chapters=%v, with_behaviors=%d, without=%v",
		summary.Loaded, summary.PromiseCount, summary.ForceArcCount, summary.HighWeightPromiseCount,
		summary.ResolutionChapters, summary.ForceArcsWithBehaviors, summary.ForceArcsWithoutBehaviors)
}

func TestPromisePlanSummary_NilPlan(t *testing.T) {
	p := &Plugin{promisePlan: nil}
	summary := p.BuildPromisePlanSummary()
	if summary == nil {
		t.Fatal("expected non-nil summary even with nil plan")
	}
	if summary.Loaded {
		t.Fatal("expected Loaded=false when plan is nil")
	}
	if summary.PromiseCount != 0 {
		t.Fatalf("expected 0 promise count, got %d", summary.PromiseCount)
	}
	t.Logf("✅ nil promise plan summary: loaded=%v", summary.Loaded)
}

func TestPromisePlanSummary_ForceArcsWithoutBehaviorsFallback(t *testing.T) {
	tests := []struct {
		name    string
		forceID string
		arcName string
		want    string // expected entry in ForceArcsWithoutBehaviors
	}{
		{"force_id present", "arc1", "Arc One", "arc1"},
		{"force_id empty, name present", "", "Arc Two", "Arc Two"},
		{"both empty", "", "", "<unnamed_force_arc>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := &NovelPromisePlan{
				ForceArcs: []NovelForceArc{
					{
						ForceID: tt.forceID,
						Name:    tt.arcName,
						// No behaviors — intentionally empty
					},
				},
			}
			p := &Plugin{promisePlan: plan}
			summary := p.BuildPromisePlanSummary()
			if summary == nil {
				t.Fatal("expected non-nil summary")
			}
			if !summary.Loaded {
				t.Fatal("expected Loaded=true")
			}
			if summary.ForceArcCount != 1 {
				t.Fatalf("expected 1 force arc, got %d", summary.ForceArcCount)
			}
			if summary.ForceArcsWithBehaviors != 0 {
				t.Fatalf("expected 0 with behaviors, got %d", summary.ForceArcsWithBehaviors)
			}
			if len(summary.ForceArcsWithoutBehaviors) != 1 {
				t.Fatalf("expected 1 without behaviors, got %v", summary.ForceArcsWithoutBehaviors)
			}
			got := summary.ForceArcsWithoutBehaviors[0]
			if got != tt.want {
				t.Fatalf("ForceArcsWithoutBehaviors[0] = %q, want %q", got, tt.want)
			}
			t.Logf("  ForceArcsWithoutBehaviors[0] = %q (expected %q)", got, tt.want)
		})
	}
}

func TestNewPluginWithConfig_AutoLoadsPromisePlan(t *testing.T) {
	compiledDir := realPromisePlanCompiledDir(t)
	p := NewPluginWithConfig(Config{
		NovelDataDir: compiledDir,
	})
	if p == nil {
		t.Fatal("expected non-nil Plugin")
	}
	if p.promisePlan == nil {
		t.Fatal("expected promisePlan to be auto-loaded from NovelDataDir")
	}
	if len(p.promisePlan.Promises) != 5 {
		t.Fatalf("expected 5 promises from real compiled dir, got %d", len(p.promisePlan.Promises))
	}
	if len(p.promisePlan.ForceArcs) != 10 {
		t.Fatalf("expected 10 force_arcs from real compiled dir, got %d", len(p.promisePlan.ForceArcs))
	}
	// Verify specific entries
	hasItaly := false
	hasScentMilan := false
	hasJiangCiFear := false
	for _, pr := range p.promisePlan.Promises {
		if pr.PromiseID == "italy" {
			hasItaly = true
			if pr.Weight != 0.85 {
				t.Fatalf("italy weight expected 0.85, got %f", pr.Weight)
			}
		}
		if pr.PromiseID == "scent_milan" {
			hasScentMilan = true
		}
	}
	for _, fa := range p.promisePlan.ForceArcs {
		if fa.ForceID == "jiang_ci_fear" {
			hasJiangCiFear = true
			if len(fa.Behaviors) != 3 {
				t.Fatalf("jiang_ci_fear expected 3 behaviors, got %d", len(fa.Behaviors))
			}
		}
	}
	if !hasItaly {
		t.Fatal("expected promise_id=italy in real compiled file")
	}
	if !hasScentMilan {
		t.Fatal("expected promise_id=scent_milan in real compiled file")
	}
	if !hasJiangCiFear {
		t.Fatal("expected force_id=jiang_ci_fear in real compiled file")
	}
	t.Logf("✅ NewPluginWithConfig auto-loads promise_plan.json: %d promises, %d force_arcs, has italy, scent_milan, jiang_ci_fear",
		len(p.promisePlan.Promises), len(p.promisePlan.ForceArcs))
}

func TestNewPluginWithConfig_ExplicitPromisePlanPreferred(t *testing.T) {
	compiledDir := realPromisePlanCompiledDir(t)
	explicitPP := &NovelPromisePlan{
		Promises: []NovelPromise{
			{PromiseID: "custom", Description: "Custom promise", CreatedChapter: 1, ExpectedResolution: 10, PromiseType: "plot", Weight: 0.5},
		},
		ForceArcs: []NovelForceArc{},
	}
	p := NewPluginWithConfig(Config{
		NovelDataDir: compiledDir,
		PromisePlan:  explicitPP,
	})
	if p == nil {
		t.Fatal("expected non-nil Plugin")
	}
	if p.promisePlan == nil {
		t.Fatal("expected promisePlan to be set from config")
	}
	if len(p.promisePlan.Promises) != 1 {
		t.Fatalf("expected 1 custom promise, got %d", len(p.promisePlan.Promises))
	}
	if p.promisePlan.Promises[0].PromiseID != "custom" {
		t.Fatalf("expected custom promise, got %s", p.promisePlan.Promises[0].PromiseID)
	}
	t.Logf("✅ explicit Config.PromisePlan preferred over file: promises=%d", len(p.promisePlan.Promises))
}

func TestPromisePlan_NovelQualityReportSummary(t *testing.T) {
	// Verify that EvaluateNovelQuality populates PromisePlanSummary
	plan := &NovelPromisePlan{
		Promises: []NovelPromise{
			{PromiseID: "italy", Description: "意大利", CreatedChapter: 6, ExpectedResolution: 23, PromiseType: "plot", Weight: 0.85},
			{PromiseID: "scent_milan", Description: "药味", CreatedChapter: 1, ExpectedResolution: 22, PromiseType: "emotional", Weight: 1.0},
		},
		ForceArcs: []NovelForceArc{
			{ForceID: "test_arc", Name: "Test", Behaviors: []NovelForceBehavior{{Chapter: 1, Description: "b1"}}},
		},
	}
	p := NewPluginWithConfig(Config{
		PromisePlan: plan,
	})
	p.LoadChaptersForQuality([]string{"chapter one text"})

	// Need at least one chapter def for the quality evaluator to work
	p.SetChapters([]ChapterDef{
		{Number: 1, Title: "Test", KeyDetails: []string{"detail1"}, Constraints: []string{"constraint1"}, BeatType: "meeting", WordTarget: 100},
	})

	report := p.EvaluateLoadedNovelQuality(context.Background())
	if report.PromisePlanSummary == nil {
		t.Fatal("expected non-nil PromisePlanSummary in quality report")
	}
	if !report.PromisePlanSummary.Loaded {
		t.Fatal("expected Loaded=true")
	}
	if report.PromisePlanSummary.PromiseCount != 2 {
		t.Fatalf("expected 2 promises, got %d", report.PromisePlanSummary.PromiseCount)
	}
	if report.PromisePlanSummary.ForceArcCount != 1 {
		t.Fatalf("expected 1 force_arc, got %d", report.PromisePlanSummary.ForceArcCount)
	}
	t.Logf("✅ NovelQualityReport.PromisePlanSummary: loaded=%v, promises=%d, force_arcs=%d",
		report.PromisePlanSummary.Loaded, report.PromisePlanSummary.PromiseCount,
		report.PromisePlanSummary.ForceArcCount)
}

func TestPromisePlan_NoPlanReportIsNil(t *testing.T) {
	// When Plugin has no promisePlan, EvaluateNovelQuality must leave
	// PromisePlanSummary as nil in the report (omitted in JSON via omitempty).
	p := NewPluginWithConfig(Config{})
	p.LoadChaptersForQuality([]string{"chapter one text"})
	p.SetChapters([]ChapterDef{
		{Number: 1, Title: "Test", KeyDetails: []string{"detail1"}, Constraints: []string{"constraint1"}, BeatType: "meeting", WordTarget: 100},
	})

	report := p.EvaluateLoadedNovelQuality(context.Background())
	if report.PromisePlanSummary != nil {
		t.Fatal("expected nil PromisePlanSummary when Plugin has no promisePlan")
	}

	// Verify JSON serialization omits the field
	data := report.JSON()
	if len(data) == 0 {
		t.Fatal("expected non-empty JSON")
	}
	// The field name promise_plan_summary must not appear
	if strings.Contains(string(data), "promise_plan_summary") {
		t.Fatal("expected promise_plan_summary to be omitted from JSON when no plan is loaded")
	}
	t.Logf("✅ no promisePlan: PromisePlanSummary=nil, JSON omits promise_plan_summary")
}

// realPromisePlanCompiledDir locates the real compiled promise_plan.json for smoke testing.
// It checks ZHONGYAOWEI_COMPILED_DIR env var first, then common paths.
// When none are found, it calls t.Skip.
func realPromisePlanCompiledDir(t *testing.T) string {
	t.Helper()

	candidates := []string{}
	if envDir := os.Getenv("ZHONGYAOWEI_COMPILED_DIR"); envDir != "" {
		candidates = append(candidates, envDir)
	}
	candidates = append(candidates,
		filepath.Clean("../novel-framework/instances/zhongyaowei/compiled"),
		"/Users/xuyao/Projects/active/ai/novel-framework/instances/zhongyaowei/compiled",
	)

	for _, dir := range candidates {
		ppPath := filepath.Join(dir, "packs", "novel", "promise_plan.json")
		if info, err := os.Stat(ppPath); err == nil && !info.IsDir() {
			return dir
		}
	}

	t.Skip("real zhongyaowei compiled promise_plan.json not found; set ZHONGYAOWEI_COMPILED_DIR to enable cross-repo smoke")
	return ""
}
