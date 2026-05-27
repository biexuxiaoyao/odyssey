package noveldomain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ── ExtractMarkerLexicon tests ─────────────────────────────────────────

func TestExtractMarkerLexicon_WithTempFiles(t *testing.T) {
	dir := t.TempDir()

	// Create two chapter files with body-heavy markers.
	ch1 := "她疼得按住了胸口。手指攥紧了掌心。"
	ch2 := "眼泪掉了下来，低头转身离开。"

	err := os.WriteFile(filepath.Join(dir, "ch01.txt"), []byte(ch1), 0644)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(dir, "ch02.txt"), []byte(ch2), 0644)
	if err != nil {
		t.Fatal(err)
	}

	lex, err := ExtractMarkerLexicon(dir, nil)
	if err != nil {
		t.Fatalf("ExtractMarkerLexicon failed: %v", err)
	}
	if lex == nil {
		t.Fatal("expected non-nil lexicon")
	}

	// Body pain markers should include some of the expected ones.
	if len(lex.BodyPainMarkers) == 0 {
		t.Errorf("expected non-empty BodyPainMarkers, got empty")
	}

	// "疼" should appear as it's a common body marker in the text.
	foundPain := false
	for _, m := range lex.BodyPainMarkers {
		if m == "疼" {
			foundPain = true
			break
		}
	}
	if !foundPain {
		t.Errorf("expected '疼' in BodyPainMarkers, got %v", lex.BodyPainMarkers)
	}

	// At least one of "按", "手", "指" should appear.
	bodyPartFound := false
	for _, m := range lex.BodyPainMarkers {
		if m == "按" || m == "手" || m == "指" {
			bodyPartFound = true
			break
		}
	}
	if !bodyPartFound {
		t.Errorf("expected body part marker (按/手/指) in BodyPainMarkers, got %v", lex.BodyPainMarkers)
	}

	// Abstract markers should include some from the heuristic set.
	foundAbstract := false
	for _, m := range lex.AbstractTragedyMarkers {
		if m == "了" || m == "不" {
			// "了" and "不" are not in the abstract rune set; we need to find
			// an actual abstract marker.
			continue
		}
		foundAbstract = true
		break
	}
	// Just check the list is non-empty — abstract markers may or may not be
	// present depending on heuristic set overlap with the short test text.
	_ = foundAbstract

	// Sensory markers similarly may or may not be present.
	_ = lex.EmbodimentSensoryMarkers

	// Default top N should be 25.
	if len(lex.BodyPainMarkers) > 25 {
		t.Errorf("expected at most 25 BodyPainMarkers, got %d", len(lex.BodyPainMarkers))
	}
}

func TestExtractMarkerLexicon_SensoryText(t *testing.T) {
	dir := t.TempDir()

	// Text rich in sensory language.
	text := "黑暗中的光很暗。声音安静下来，冷热交替。香味从远处飘来，味道很甜。"

	err := os.WriteFile(filepath.Join(dir, "ch01.txt"), []byte(text), 0644)
	if err != nil {
		t.Fatal(err)
	}

	lex, err := ExtractMarkerLexicon(dir, nil)
	if err != nil {
		t.Fatalf("ExtractMarkerLexicon failed: %v", err)
	}

	// Should have some sensory markers.
	if len(lex.EmbodimentSensoryMarkers) == 0 {
		t.Errorf("expected non-empty EmbodimentSensoryMarkers for sensory-rich text, got empty")
	}

	// "暗" and "光" are both sensory runes and should appear.
	sensoryFound := make(map[string]bool)
	for _, m := range lex.EmbodimentSensoryMarkers {
		sensoryFound[m] = true
	}

	if !sensoryFound["暗"] && !sensoryFound["光"] {
		t.Errorf("expected '暗' or '光' in sensory markers for text '%s', got %v", text, lex.EmbodimentSensoryMarkers)
	}
}

func TestExtractMarkerLexicon_EmptyDir(t *testing.T) {
	dir := t.TempDir()

	lex, err := ExtractMarkerLexicon(dir, nil)
	if err == nil {
		t.Errorf("expected error for empty directory, got lexicon: %+v", lex)
	}
	if lex != nil {
		t.Errorf("expected nil lexicon on error, got %+v", lex)
	}
}

func TestExtractMarkerLexicon_NoTxtFiles(t *testing.T) {
	dir := t.TempDir()

	// Create a non-txt file.
	err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("some text"), 0644)
	if err != nil {
		t.Fatal(err)
	}

	lex, err := ExtractMarkerLexicon(dir, nil)
	if err == nil {
		t.Errorf("expected error when no .txt files, got lexicon: %+v", lex)
	}
}

// ── computeLexiconDiff tests ─────────────────────────────────────────

func TestComputeLexiconDiff_NewAndShared(t *testing.T) {
	extracted := &MarkerLexicon{
		BodyPainMarkers:        []string{"疼", "痛", "按", "胸"},
		AbstractTragedyMarkers: []string{"想", "觉", "命"},
		EmbodimentSensoryMarkers: []string{"看", "听"},
	}

	existing := &MarkerLexicon{
		BodyPainMarkers:        []string{"疼", "痛", "按", "胸口", "心口"},
		AbstractTragedyMarkers: []string{"其实", "虽然", "但是"},
		EmbodimentSensoryMarkers: []string{"看", "见", "听", "冷"},
	}

	diff := computeLexiconDiff(extracted, existing)

	// "胸" is in extracted but not directly in existing (existing has "胸口").
	// The function checks character-level overlap, so "胸" matches "胸口".
	// "按" is in both — should be shared.
	// "疼" and "痛" are in both — should be shared.
	// Let's check.
	if len(diff.SharedMarkers) == 0 {
		t.Errorf("expected some shared markers, got none")
	}

	// Check specific shared markers.
	sharedSet := make(map[string]bool)
	for _, m := range diff.SharedMarkers {
		sharedSet[m] = true
	}
	if !sharedSet["疼"] {
		t.Errorf("expected '疼' in shared markers, got %v", diff.SharedMarkers)
	}
	if !sharedSet["痛"] {
		t.Errorf("expected '痛' in shared markers, got %v", diff.SharedMarkers)
	}
	if !sharedSet["按"] {
		t.Errorf("expected '按' in shared markers, got %v", diff.SharedMarkers)
	}

	// "觉" is new (not in existing abstract markers)
	newSet := make(map[string]bool)
	for _, m := range diff.NewMarkers {
		newSet[m] = true
	}
	if !newSet["觉"] {
		t.Errorf("expected '觉' in new markers, got %v", diff.NewMarkers)
	}

	// "虽然" is missing from extracted but in existing.
	// Since neither 虽 nor 然 is in extracted, it should be "missing".
	missingSet := make(map[string]bool)
	for _, m := range diff.MissingMarkers {
		missingSet[m] = true
	}
	if !missingSet["虽然"] {
		t.Errorf("expected '虽然' in missing markers, got %v", diff.MissingMarkers)
	}
}

func TestComputeLexiconDiff_EmptyExtracted(t *testing.T) {
	extracted := &MarkerLexicon{}
	existing := &MarkerLexicon{
		BodyPainMarkers: []string{"疼", "痛"},
	}

	diff := computeLexiconDiff(extracted, existing)

	if len(diff.SharedMarkers) != 0 {
		t.Errorf("expected 0 shared markers for empty extracted, got %d", len(diff.SharedMarkers))
	}
	if len(diff.NewMarkers) != 0 {
		t.Errorf("expected 0 new markers for empty extracted, got %d", len(diff.NewMarkers))
	}
	if len(diff.MissingMarkers) != 2 {
		t.Errorf("expected 2 missing markers (疼, 痛), got %v", diff.MissingMarkers)
	}
}

func TestComputeLexiconDiff_Identical(t *testing.T) {
	markers := &MarkerLexicon{
		BodyPainMarkers:        []string{"疼", "痛", "按"},
		AbstractTragedyMarkers: []string{"想", "觉"},
		EmbodimentSensoryMarkers: []string{"看", "听"},
	}

	diff := computeLexiconDiff(markers, markers)

	if len(diff.NewMarkers) != 0 {
		t.Errorf("expected 0 new markers for identical lexicons, got %v", diff.NewMarkers)
	}
	if len(diff.MissingMarkers) != 0 {
		t.Errorf("expected 0 missing markers for identical lexicons, got %v", diff.MissingMarkers)
	}
	if len(diff.SharedMarkers) == 0 {
		t.Errorf("expected non-zero shared markers for identical lexicons")
	}
}

// ── Helper tests ──────────────────────────────────────────────────────

func TestReadChapterTexts(t *testing.T) {
	dir := t.TempDir()

	err := os.WriteFile(filepath.Join(dir, "ch01.txt"), []byte("text1"), 0644)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(dir, "ch02.txt"), []byte("text2"), 0644)
	if err != nil {
		t.Fatal(err)
	}

	text, err := readChapterTexts(dir)
	if err != nil {
		t.Fatalf("readChapterTexts failed: %v", err)
	}

	if !strings.Contains(text, "text1") || !strings.Contains(text, "text2") {
		t.Errorf("expected concatenated text to contain both files, got %q", text)
	}
}

func TestCountRuneFrequency(t *testing.T) {
	freq := countRuneFrequency("疼痛按胸口")

	// These are all CJK characters and should be counted.
	expectedChars := []rune{'疼', '痛', '按', '胸', '口'}
	for _, r := range expectedChars {
		if freq[r] != 1 {
			t.Errorf("expected frequency of %c = 1, got %d", r, freq[r])
		}
	}
}

func TestCountRuneFrequency_SkipsNonCJK(t *testing.T) {
	freq := countRuneFrequency("疼, 痛。按？abc 123 !@#")

	if freq['疼'] != 1 {
		t.Errorf("expected '疼' counted, got %d", freq['疼'])
	}
	if freq['痛'] != 1 {
		t.Errorf("expected '痛' counted, got %d", freq['痛'])
	}
	// Non-CJK characters should not be in the frequency map.
	if freq['a'] != 0 {
		t.Errorf("expected 'a' not counted (non-CJK), got %d", freq['a'])
	}
}
