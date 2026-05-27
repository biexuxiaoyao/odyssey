package noveldomain

import (
	"strings"
	"testing"
)

func TestEmbodimentDiagnosis_DimensionScores(t *testing.T) {
	t.Run("dimension scores from style report", func(t *testing.T) {
		ch := ChapterDef{Number: 1, Title: "test"}
		report := &StyleConsistencyReport{
			SomaticDensity:         0.25,
			ActionDensity:          0.20,
			SensoryDensity:         0.15,
			PsychologicalDensity:   0.30,
			LanguageFatigue:        0.1,
			NarrativeDistanceDrift: 0.1,
		}
		scores := computeEmbodimentDimensionScores(ch, "", report)

		// Somatic: min(100, 0.25*200) = 50
		if scores[WeakSomatic] < 48 || scores[WeakSomatic] > 52 {
			t.Errorf("WeakSomatic expected ~50, got %.1f", scores[WeakSomatic])
		}
		// Action: min(100, 0.20*200) = 40
		if scores[WeakAction] < 38 || scores[WeakAction] > 42 {
			t.Errorf("WeakAction expected ~40, got %.1f", scores[WeakAction])
		}
		// Sensory: min(100, 0.15*200) = 30
		if scores[WeakSensory] < 28 || scores[WeakSensory] > 32 {
			t.Errorf("WeakSensory expected ~30, got %.1f", scores[WeakSensory])
		}
		// EmbodiedPsych: min(100, 0.25/0.30*100) = ~83.3
		if scores[WeakEmbodiedPsych] < 80 || scores[WeakEmbodiedPsych] > 86 {
			t.Errorf("WeakEmbodiedPsych expected ~83, got %.1f", scores[WeakEmbodiedPsych])
		}
	})

	t.Run("low densities produce weak scores", func(t *testing.T) {
		ch := ChapterDef{Number: 1, Title: "test"}
		report := &StyleConsistencyReport{
			SomaticDensity:         0.05,
			ActionDensity:          0.04,
			SensoryDensity:         0.03,
			PsychologicalDensity:   0.01, // below 0.02 threshold, triggers else branch = 50
			LanguageFatigue:        0.5,
			NarrativeDistanceDrift: 0.4,
		}
		scores := computeEmbodimentDimensionScores(ch, "", report)

		// Somatic: min(100, 0.05*200) = 10
		if scores[WeakSomatic] >= 30 {
			t.Errorf("WeakSomatic expected < 30 for low density, got %.1f", scores[WeakSomatic])
		}
		// Action: min(100, 0.04*200) = 8
		if scores[WeakAction] >= 30 {
			t.Errorf("WeakAction expected < 30 for low density, got %.1f", scores[WeakAction])
		}
		// Sensory: min(100, 0.03*200) = 6
		if scores[WeakSensory] >= 30 {
			t.Errorf("WeakSensory expected < 30 for low density, got %.1f", scores[WeakSensory])
		}
		// EmbodiedPsych: psych=0.01 <= 0.02, falls to else branch = 50
		if scores[WeakEmbodiedPsych] < 45 || scores[WeakEmbodiedPsych] > 55 {
			t.Errorf("WeakEmbodiedPsych expected ~50 when psych below threshold, got %.1f", scores[WeakEmbodiedPsych])
		}
	})

	t.Run("prose-only fallback with body markers", func(t *testing.T) {
		ch := ChapterDef{Number: 1, Title: "test"}
		// Prose with body pain markers should produce moderate somatic score.
		prose := "疼。疼得她按住了胸口。"
		scores := computeEmbodimentDimensionScores(ch, prose, nil)

		if scores[WeakSomatic] < 20 {
			t.Errorf("WeakSomatic expected > 20 for prose with body markers, got %.1f", scores[WeakSomatic])
		}
		// Explanation should be low (good) since there are few abstract markers.
		if scores[WeakExplanation] < 60 {
			t.Errorf("WeakExplanation expected > 60 for somatic-heavy prose, got %.1f", scores[WeakExplanation])
		}
	})

	t.Run("prose-only fallback empty prose", func(t *testing.T) {
		ch := ChapterDef{Number: 1, Title: "test"}
		scores := computeEmbodimentDimensionScores(ch, "", nil)

		// All fallbacks should return reasonable defaults, not NaN or 0.
		for _, dim := range []EmbodimentWeakness{WeakSomatic, WeakAction, WeakSensory, WeakEmbodiedPsych, WeakExplanation} {
			if scores[dim] < 0 || scores[dim] > 100 {
				t.Errorf("dimension %s out of range [0,100]: %.1f", dim, scores[dim])
			}
		}
	})
}

func TestEmbodimentDiagnosis_WeakestDimensions(t *testing.T) {
	t.Run("identifies somatic weak when below threshold", func(t *testing.T) {
		scores := map[EmbodimentWeakness]float64{
			WeakSomatic:       15, // < 30
			WeakAction:        50, // >= 30
			WeakSensory:       60, // >= 30
			WeakEmbodiedPsych: 70, // >= 30
			WeakExplanation:   80, // >= 50
		}
		weak := identifyWeakestDimensions(scores)
		if len(weak) != 1 || weak[0] != WeakSomatic {
			t.Errorf("expected [WeakSomatic], got %v", weak)
		}
	})

	t.Run("identifies multiple weak sorted by severity", func(t *testing.T) {
		scores := map[EmbodimentWeakness]float64{
			WeakSomatic:       25, // below 30 by 5
			WeakAction:        10, // below 30 by 20 — worst
			WeakSensory:       60, // ok
			WeakEmbodiedPsych: 20, // below 30 by 10
			WeakExplanation:   40, // below 50 by 10
		}
		weak := identifyWeakestDimensions(scores)
		if len(weak) != 4 {
			t.Errorf("expected 4 weak dimensions, got %d: %v", len(weak), weak)
		}
		// WeakAction should be first (severity 20, worst).
		if weak[0] != WeakAction {
			t.Errorf("expected WeakAction first, got %v", weak[0])
		}
	})

	t.Run("all strong yields empty", func(t *testing.T) {
		scores := map[EmbodimentWeakness]float64{
			WeakSomatic:       80,
			WeakAction:        75,
			WeakSensory:       70,
			WeakEmbodiedPsych: 85,
			WeakExplanation:   90,
		}
		weak := identifyWeakestDimensions(scores)
		if len(weak) != 0 {
			t.Errorf("expected no weak dimensions, got %v", weak)
		}
	})
}

func TestEmbodimentDiagnosis_RepairFocus(t *testing.T) {
	t.Run("generates correct Chinese repair text", func(t *testing.T) {
		weak := []EmbodimentWeakness{WeakSomatic, WeakAction, WeakExplanation}
		focus := generateRepairFocus(weak)

		if len(focus) != 3 {
			t.Fatalf("expected 3 repair texts, got %d", len(focus))
		}

		if !strings.Contains(focus[0], "身体锚点") {
			t.Errorf("expected somatic repair text, got %q", focus[0])
		}
		if !strings.Contains(focus[1], "动作密度") {
			t.Errorf("expected action repair text, got %q", focus[1])
		}
		if !strings.Contains(focus[2], "解释") {
			t.Errorf("expected explanation repair text, got %q", focus[2])
		}
	})

	t.Run("empty weak list yields nil", func(t *testing.T) {
		if focus := generateRepairFocus(nil); focus != nil {
			t.Errorf("expected nil for empty weak list, got %v", focus)
		}
	})
}

func TestEmbodimentDiagnosis_PriorityOrdering(t *testing.T) {
	defs := []ChapterDef{
		{Number: 1, Title: "两个保温杯", BeatType: "meeting", VolumeNum: 1},
		{Number: 14, Title: "决定性错过", BeatType: "decisive_miss", VolumeNum: 2},
		{Number: 19, Title: "回望", BeatType: "look_back", VolumeNum: 3},
	}

	// Style reports designed to create different weak dimension counts.
	// ch14: very low densities → lots of weak dimensions.
	// ch19: moderate but below threshold in some areas.
	// ch1: strong (no weak dimensions).
	review := &StyleConsistencyReview{
		ChapterReports: []StyleConsistencyReport{
			{
				Chapter:                1,
				SomaticDensity:         0.40,
				ActionDensity:          0.35,
				SensoryDensity:         0.30,
				PsychologicalDensity:   0.20,
				LanguageFatigue:        0.05,
				NarrativeDistanceDrift: 0.05,
			},
			{
				Chapter:                14,
				SomaticDensity:         0.08,
				ActionDensity:          0.06,
				SensoryDensity:         0.04,
				PsychologicalDensity:   0.25,
				LanguageFatigue:        0.4,
				NarrativeDistanceDrift: 0.3,
			},
			{
				Chapter:                19,
				SomaticDensity:         0.12,
				ActionDensity:          0.10,
				SensoryDensity:         0.08,
				PsychologicalDensity:   0.18,
				LanguageFatigue:        0.3,
				NarrativeDistanceDrift: 0.2,
			},
		},
	}

	chapters := []string{"", "", ""}

	r := BuildEmbodimentDiagnosis(defs, chapters, review)
	if r == nil {
		t.Fatal("BuildEmbodimentDiagnosis returned nil")
	}

	if r.Version != embodimentDiagnosisVersion {
		t.Errorf("expected version %q, got %q", embodimentDiagnosisVersion, r.Version)
	}

	if len(r.Chapters) != 3 {
		t.Fatalf("expected 3 chapters, got %d", len(r.Chapters))
	}

	t.Run("priority repairs sorted by weak dimension count", func(t *testing.T) {
		if len(r.PriorityRepairs) == 0 {
			t.Fatal("expected at least 1 priority repair")
		}

		// ch14 should have the most weak dimensions.
		ch14 := r.PriorityRepairs[0]
		if ch14.Chapter != 14 {
			t.Errorf("expected ch14 first (most weak dims), got ch%02d", ch14.Chapter)
		}

		// RepairPriority should be set.
		if ch14.RepairPriority != 1 {
			t.Errorf("expected RepairPriority=1 for ch14, got %d", ch14.RepairPriority)
		}
	})

	t.Run("weak dimension counts match expectations", func(t *testing.T) {
		// ch14 has low somatic (16), action (12), sensory (8) → 3 weak somatic/action/sensory.
		// Plus explanation likely weak due to high drift.
		ch14 := r.PriorityRepairs[0]
		if ch14.Chapter != 14 {
			t.Skip("ch14 not first, can't verify")
		}
		if len(ch14.WeakestDimensions) < 2 {
			t.Errorf("expected ch14 to have at least 2 weak dimensions, got %d: %v",
				len(ch14.WeakestDimensions), ch14.WeakestDimensions)
		}
	})

	t.Run("summary generated", func(t *testing.T) {
		if r.Summary == "" {
			t.Error("expected non-empty summary")
		}
	})
}

func TestEmbodimentDiagnosis_EmptyInput(t *testing.T) {
	t.Run("empty defs returns nil", func(t *testing.T) {
		r := BuildEmbodimentDiagnosis(nil, nil, nil)
		if r != nil {
			t.Error("expected nil for empty defs")
		}
	})

	t.Run("nil review doesn't panic", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 1, Title: "test", BeatType: "meeting", VolumeNum: 1},
		}
		r := BuildEmbodimentDiagnosis(defs, []string{""}, nil)
		if r == nil {
			t.Fatal("expected non-nil result")
		}
		if len(r.Chapters) != 1 {
			t.Errorf("expected 1 chapter, got %d", len(r.Chapters))
		}
	})
}

func TestEmbodimentDiagnosis_AllStrongDimensions(t *testing.T) {
	defs := []ChapterDef{
		{Number: 1, Title: "strong ch", BeatType: "meeting", VolumeNum: 1},
	}
	review := &StyleConsistencyReview{
		ChapterReports: []StyleConsistencyReport{
			{
				Chapter:                1,
				SomaticDensity:         0.50,
				ActionDensity:          0.50,
				SensoryDensity:         0.50,
				PsychologicalDensity:   0.30,
				LanguageFatigue:        0.05,
				NarrativeDistanceDrift: 0.05,
			},
		},
	}

	r := BuildEmbodimentDiagnosis(defs, []string{""}, review)
	if r == nil {
		t.Fatal("BuildEmbodimentDiagnosis returned nil")
	}

	if len(r.PriorityRepairs) != 0 {
		t.Errorf("expected no priority repairs for all-strong dimensions, got %d", len(r.PriorityRepairs))
	}
}

func TestFormatEmbodimentDiagnosisShort(t *testing.T) {
	defs := []ChapterDef{
		{Number: 14, Title: "决定性错过", BeatType: "decisive_miss", VolumeNum: 2},
	}
	review := &StyleConsistencyReview{
		ChapterReports: []StyleConsistencyReport{
			{
				Chapter:                14,
				SomaticDensity:         0.08,
				ActionDensity:          0.06,
				SensoryDensity:         0.04,
				PsychologicalDensity:   0.25,
				LanguageFatigue:        0.4,
				NarrativeDistanceDrift: 0.3,
			},
		},
	}

	r := BuildEmbodimentDiagnosis(defs, []string{""}, review)
	if r == nil {
		t.Fatal("BuildEmbodimentDiagnosis returned nil")
	}

	output := FormatEmbodimentDiagnosisShort(r)
	if output == "" {
		t.Fatal("expected non-empty format output")
	}
	if !strings.Contains(output, embodimentDiagnosisVersion) {
		t.Errorf("expected output to contain version %q", embodimentDiagnosisVersion)
	}
	if !strings.Contains(output, "ch14") {
		t.Errorf("expected output to contain ch14 entry")
	}
	if !strings.Contains(output, "决定性错过") {
		t.Errorf("expected output to contain chapter title")
	}
}

func TestFormatEmbodimentDiagnosisShort_Nil(t *testing.T) {
	output := FormatEmbodimentDiagnosisShort(nil)
	if output == "" {
		t.Fatal("expected non-empty output for nil input")
	}
	if !strings.Contains(output, "no data") {
		t.Errorf("expected 'no data' message for nil, got %q", output)
	}
}

func TestWeakestSeverity(t *testing.T) {
	t.Run("no weak dimensions returns 0", func(t *testing.T) {
		if got := weakestSeverity(nil, nil); got != 0 {
			t.Errorf("expected 0, got %.1f", got)
		}
	})

	t.Run("returns max severity", func(t *testing.T) {
		scores := map[EmbodimentWeakness]float64{
			WeakSomatic: 10, // severity = 20
			WeakAction:  5,  // severity = 25 — max
		}
		weak := []EmbodimentWeakness{WeakSomatic, WeakAction}
		got := weakestSeverity(scores, weak)
		if got < 24 || got > 26 {
			t.Errorf("expected ~25, got %.1f", got)
		}
	})
}

func TestGenerateEmbodimentSummary(t *testing.T) {
	t.Run("no chapters", func(t *testing.T) {
		s := generateEmbodimentSummary(nil)
		if s != "无诊断数据" {
			t.Errorf("expected '无诊断数据', got %q", s)
		}
	})

	t.Run("some weak chapters", func(t *testing.T) {
		chapters := []ChapterEmbodimentDiagnosis{
			{Chapter: 1, WeakestDimensions: []EmbodimentWeakness{WeakSomatic}},
			{Chapter: 2, WeakestDimensions: nil},
			{Chapter: 3, WeakestDimensions: []EmbodimentWeakness{WeakAction, WeakExplanation}},
		}
		s := generateEmbodimentSummary(chapters)
		if !strings.Contains(s, "2/3章") {
			t.Errorf("expected '2/3章' in summary, got %q", s)
		}
	})
}
