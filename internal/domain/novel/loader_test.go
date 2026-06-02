package noveldomain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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
