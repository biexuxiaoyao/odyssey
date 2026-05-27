package noveldomain

import (
	"strings"
	"testing"
)

func TestComputeExpectedWeight(t *testing.T) {
	tests := []struct {
		name    string
		ch      ChapterDef
		wantMin float64
		wantMax float64
	}{
		{
			name: "meeting volume 1, no resolved threads",
			ch: ChapterDef{
				Number:    1,
				BeatType:  "meeting",
				VolumeNum: 1,
			},
			wantMin: 29,
			wantMax: 31,
		},
		{
			name: "decisive_miss volume 2 adds vol factor",
			ch: ChapterDef{
				Number:    14,
				BeatType:  "decisive_miss",
				VolumeNum: 2,
			},
			wantMin: 85,
			wantMax: 95,
		},
		{
			name: "look_back volume 3 is capped at 100",
			ch: ChapterDef{
				Number:    19,
				BeatType:  "look_back",
				VolumeNum: 3,
			},
			wantMin: 85,
			wantMax: 100,
		},
		{
			name: "resolved threads add bonus",
			ch: ChapterDef{
				Number:    25,
				BeatType:  "release",
				VolumeNum: 3,
				PlotThreads: []ChapterThread{
					{Title: "A", Status: "resolved"},
					{Title: "B", Status: "resolved"},
				},
			},
			wantMin: 85,
			wantMax: 100,
		},
		{
			name: "unknown beat type defaults to 50",
			ch: ChapterDef{
				Number:    1,
				BeatType:  "unknown_beat",
				VolumeNum: 1,
			},
			wantMin: 49,
			wantMax: 51,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := computeExpectedWeight(tt.ch)
			if got < tt.wantMin || got > tt.wantMax {
				t.Errorf("computeExpectedWeight(%+v) = %.1f, want between %.1f and %.1f",
					tt.ch, got, tt.wantMin, tt.wantMax)
			}
		})
	}
}

func TestComputePainSignalDensity(t *testing.T) {
	t.Run("empty prose yields 0", func(t *testing.T) {
		if got := computePainSignalDensity(""); got != 0 {
			t.Errorf("expected 0, got %.1f", got)
		}
	})

	t.Run("prose with body pain markers", func(t *testing.T) {
		// "疼" and "胸口" are body pain markers
		prose := "她胸口发疼，按住了心口。"
		got := computePainSignalDensity(prose)
		if got <= 0 {
			t.Errorf("expected > 0 pain density for prose with body markers, got %.1f", got)
		}
	})

	t.Run("prose without body pain markers yields low density", func(t *testing.T) {
		prose := "这是普通的句子，不包含身体标记词语。"
		got := computePainSignalDensity(prose)
		if got >= 20 {
			t.Errorf("expected low pain density for prose without body markers, got %.1f", got)
		}
	})
}

func TestComputeExplanationRatio(t *testing.T) {
	t.Run("high ratio from abstract prose", func(t *testing.T) {
		ch := ChapterDef{Number: 1, Title: "test"}
		prose := "其实命运注定了遗憾。虽然难过，但是觉得悲伤。"
		got := computeExplanationRatio(ch, prose, nil)
		if got < 0.3 {
			t.Errorf("expected high explanation ratio for abstract prose, got %.3f", got)
		}
	})

	t.Run("low ratio from somatic-anchored prose via style report", func(t *testing.T) {
		ch := ChapterDef{Number: 1, Title: "test"}
		prose := "她疼得按住了胸口。"
		report := &StyleConsistencyReport{
			PsychologicalDensity:   0.1,
			SomaticDensity:         0.15, // > 0.03, provides body anchor
			NarrativeDistanceDrift: 0.1,
		}
		got := computeExplanationRatio(ch, prose, report)
		if got > 0.3 {
			t.Errorf("expected low explanation ratio for somatic-anchored prose, got %.3f", got)
		}
	})

	t.Run("empty prose no report yields default 0.5", func(t *testing.T) {
		got := computeExplanationRatio(ChapterDef{}, "", nil)
		if got < 0.4 || got > 0.6 {
			t.Errorf("expected ~0.5 for empty prose, got %.3f", got)
		}
	})
}

func TestComputeTragedyEmbodiment(t *testing.T) {
	t.Run("high embodiment from report", func(t *testing.T) {
		ch := ChapterDef{Number: 1, Title: "test"}
		report := &StyleConsistencyReport{
			SomaticDensity:         0.9,
			SensoryDensity:         0.9,
			ActionDensity:          0.7,
			PsychologicalDensity:   0.6,
			LanguageFatigue:        0.05,
			NarrativeDistanceDrift: 0.05,
		}
		got := computeTragedyEmbodiment(ch, "", report)
		if got < 60 {
			t.Errorf("expected high embodiment >= 60, got %.1f", got)
		}
	})

	t.Run("fatigue and drift penalize embodiment", func(t *testing.T) {
		ch := ChapterDef{Number: 1, Title: "test"}
		report := &StyleConsistencyReport{
			SomaticDensity:         0.2,
			SensoryDensity:         0.2,
			ActionDensity:          0.2,
			LanguageFatigue:        0.8,
			NarrativeDistanceDrift: 0.7,
		}
		got := computeTragedyEmbodiment(ch, "", report)
		if got > 60 {
			t.Errorf("expected lower embodiment due to fatigue/drift penalties, got %.1f", got)
		}
	})

	t.Run("prose-only fallback with body markers", func(t *testing.T) {
		ch := ChapterDef{Number: 1, Title: "test"}
		prose := "疼。疼得按住了胸口。握紧的手指在发冷。"
		got := computeTragedyEmbodiment(ch, prose, nil)
		if got < 30 {
			t.Errorf("expected moderate embodiment from body markers, got %.1f", got)
		}
	})

	t.Run("empty prose fallback yields 30", func(t *testing.T) {
		got := computeTragedyEmbodiment(ChapterDef{}, "", nil)
		if got != 30 {
			t.Errorf("expected 30 for empty prose fallback, got %.1f", got)
		}
	})
}

func TestDetectHitCategories(t *testing.T) {
	t.Run("pain point present with body markers", func(t *testing.T) {
		ch := ChapterDef{
			Number:    5,
			BeatType:  "first_retreat",
			VolumeNum: 2,
		}
		prose := "疼。疼得她按住了胸口。"
		present, missing := detectHitCategories(ch, prose, nil)
		_ = missing
		if !containsHitCategory(present, HitPainPoint) {
			t.Errorf("expected HitPainPoint in present, got %v", present)
		}
	})

	t.Run("delayed hit present with foreshadowing", func(t *testing.T) {
		ch := ChapterDef{
			Number:    1,
			BeatType:  "meeting",
			VolumeNum: 1,
			Foreshadowing: []ChapterShadow{
				{Description: "A", Status: "planted"},
			},
		}
		prose := "hello"
		present, missing := detectHitCategories(ch, prose, nil)
		_ = missing
		if !containsHitCategory(present, HitDelayedHit) {
			t.Errorf("expected HitDelayedHit in present, got %v", present)
		}
	})

	t.Run("immersion break from abstract-heavy prose", func(t *testing.T) {
		ch := ChapterDef{
			Number:    1,
			BeatType:  "meeting",
			VolumeNum: 1,
		}
		// Many abstract markers, very few body markers
		prose := strings.Repeat("其实虽然但是命运注定遗憾难过悲伤如果要是假如觉得感到知道明白理解以为认为 ", 5)
		present, missing := detectHitCategories(ch, prose, nil)
		_ = missing
		if !containsHitCategory(present, HitImmersionBreak) {
			t.Errorf("expected HitImmersionBreak in present for abstract-heavy prose, got %v", present)
		}
	})

	t.Run("heavy chapter missing pain point", func(t *testing.T) {
		ch := ChapterDef{
			Number:    14,
			BeatType:  "decisive_miss",
			VolumeNum: 2,
		}
		prose := "这是中性的段落，不包含身体标记词语。"
		present, missing := detectHitCategories(ch, prose, nil)
		_ = present
		if !containsHitCategory(missing, HitPainPoint) {
			t.Errorf("expected HitPainPoint in missing for decisive_miss without pain markers, got %v", missing)
		}
	})

	t.Run("irony chapters get delayed hit without foreshadowing", func(t *testing.T) {
		ch := ChapterDef{
			Number:    12, // irony chapter
			BeatType:  "undercurrent",
			VolumeNum: 2,
		}
		prose := "hello"
		present, missing := detectHitCategories(ch, prose, nil)
		_ = missing
		if !containsHitCategory(present, HitDelayedHit) {
			t.Errorf("expected HitDelayedHit in present for irony chapter ch12, got %v", present)
		}
	})
}

func TestBuildReaderHitMap(t *testing.T) {
	defs := []ChapterDef{
		{
			Number:    1,
			Title:     "两个保温杯",
			BeatType:  "meeting",
			VolumeNum: 1,
			PlotThreads: []ChapterThread{
				{Title: "connection", Status: "introduced"},
			},
		},
		{
			Number:    14,
			Title:     "决定性错过",
			BeatType:  "decisive_miss",
			VolumeNum: 2,
			PlotThreads: []ChapterThread{
				{Title: "connection", Status: "resolved"},
			},
			Foreshadowing: []ChapterShadow{
				{Description: "foreboding", Status: "planted"},
			},
		},
		{
			Number:    19,
			Title:     "回望",
			BeatType:  "look_back",
			VolumeNum: 3,
			Foreshadowing: []ChapterShadow{
				{Description: "callback", Status: "reinforced"},
			},
		},
	}

	chapters := []string{
		"她握着一个保温杯，低头不说话。",
		"这是一个普通的段落，没有任何身体相关的词语。",
		"疼。疼得她按住了心口。眼泪掉了下来。",
	}

	report := NovelQualityReport{
		Chapters: []ChapterQualityReport{
			{Chapter: 1, Score: 77.2},
			{Chapter: 14, Score: 72.8},
			{Chapter: 19, Score: 71.2},
		},
		StyleConsistency: &StyleConsistencyReview{
			ChapterReports: []StyleConsistencyReport{
				{
					Chapter:                1,
					SomaticDensity:         0.05,
					SensoryDensity:         0.08,
					ActionDensity:          0.1,
					LanguageFatigue:        0.1,
					NarrativeDistanceDrift: 0.1,
				},
				{
					Chapter:                14,
					SomaticDensity:         0.02,
					SensoryDensity:         0.05,
					ActionDensity:          0.04,
					LanguageFatigue:        0.3,
					NarrativeDistanceDrift: 0.2,
				},
				{
					Chapter:                19,
					SomaticDensity:         0.15,
					SensoryDensity:         0.2,
					ActionDensity:          0.12,
					LanguageFatigue:        0.08,
					NarrativeDistanceDrift: 0.05,
				},
			},
		},
		ReaderHitMap: nil,
	}

	m := BuildReaderHitMap(report, defs, chapters, report.StyleConsistency)
	if m == nil {
		t.Fatal("BuildReaderHitMap returned nil")
	}

	if m.Version != readerHitMapVersion {
		t.Errorf("expected version %q, got %q", readerHitMapVersion, m.Version)
	}

	if len(m.Chapters) != 3 {
		t.Fatalf("expected 3 chapters, got %d", len(m.Chapters))
	}

	t.Run("chapter 1 low expected weight", func(t *testing.T) {
		p := m.Chapters[0]
		if p.Chapter != 1 {
			t.Fatalf("expected chapter 1, got %d", p.Chapter)
		}
		if p.ExpectedWeight > 50 {
			t.Errorf("expected low expected weight for meeting beat, got %.1f", p.ExpectedWeight)
		}
	})

	t.Run("chapter 14 high hit gap", func(t *testing.T) {
		p := m.Chapters[1]
		if p.Chapter != 14 {
			t.Fatalf("expected chapter 14, got %d", p.Chapter)
		}
		if p.ExpectedWeight < 80 {
			t.Errorf("expected high expected weight for decisive_miss volume 2, got %.1f", p.ExpectedWeight)
		}
		// With low somatic/sensory/action density and moderate fatigue,
		// embodiment should be low, creating a large gap
		if p.ReaderHitGap < 15 {
			t.Errorf("expected ReaderHitGap >= 15 for decisive_miss with weak prose, got %.1f", p.ReaderHitGap)
		}
	})

	t.Run("chapter 19 high pain signal from body markers", func(t *testing.T) {
		p := m.Chapters[2]
		if p.Chapter != 19 {
			t.Fatalf("expected chapter 19, got %d", p.Chapter)
		}
		if p.PainSignalDensity < 10 {
			t.Errorf("expected high pain signal density for chapter with body markers, got %.1f", p.PainSignalDensity)
		}
	})

	t.Run("emotional weak chapters sorted descending by hit gap", func(t *testing.T) {
		if len(m.EmotionalWeakChapters) == 0 {
			t.Log("no emotional weak chapters (all hit gaps < 15)")
			return
		}
		for i := 1; i < len(m.EmotionalWeakChapters); i++ {
			if m.EmotionalWeakChapters[i-1].ReaderHitGap < m.EmotionalWeakChapters[i].ReaderHitGap {
				t.Errorf("emotional weak chapters not sorted descending: prev=%.1f curr=%.1f",
					m.EmotionalWeakChapters[i-1].ReaderHitGap, m.EmotionalWeakChapters[i].ReaderHitGap)
			}
		}
	})

	t.Run("sort_by_hit_gap includes all chapters", func(t *testing.T) {
		if len(m.SortByHitGap) != 3 {
			t.Errorf("expected SortByHitGap to have 3 entries, got %d", len(m.SortByHitGap))
		}
	})

	t.Run("hit types correctly detected", func(t *testing.T) {
		ch19 := m.Chapters[2]
		if !containsHitCategory(ch19.HitTypesPresent, HitPainPoint) {
			t.Errorf("expected chapter 19 to have HitPainPoint present, got %v", ch19.HitTypesPresent)
		}

		ch14 := m.Chapters[1]
		if !containsHitCategory(ch14.HitTypesPresent, HitDelayedHit) {
			t.Errorf("expected chapter 14 to have HitDelayedHit, got %v", ch14.HitTypesPresent)
		}
	})
}

func TestBuildReaderHitMapEmpty(t *testing.T) {
	t.Run("empty defs returns nil", func(t *testing.T) {
		m := BuildReaderHitMap(NovelQualityReport{}, nil, nil, nil)
		if m != nil {
			t.Error("expected nil for empty defs")
		}
	})
}

func TestBuildReaderHitMapMissingDataIsSafe(t *testing.T) {
	defs := []ChapterDef{
		{
			Number:    1,
			Title:     "test",
			BeatType:  "meeting",
			VolumeNum: 1,
		},
	}

	t.Run("nil style review doesn't panic", func(t *testing.T) {
		m := BuildReaderHitMap(NovelQualityReport{}, defs, []string{""}, nil)
		if m == nil {
			t.Fatal("expected non-nil result")
		}
		if len(m.Chapters) != 1 {
			t.Errorf("expected 1 chapter, got %d", len(m.Chapters))
		}
	})

	t.Run("fewer chapter texts than defs falls back to empty", func(t *testing.T) {
		m := BuildReaderHitMap(NovelQualityReport{}, defs, nil, nil)
		if m == nil || len(m.Chapters) != 1 {
			t.Errorf("expected 1 chapter with empty prose fallback, got %v", m)
		}
	})

	t.Run("missing score map is safe", func(t *testing.T) {
		m := BuildReaderHitMap(NovelQualityReport{}, defs, []string{"test"}, nil)
		if m == nil || m.Chapters[0].Score != 0 {
			t.Errorf("expected score 0 for missing score map, got %.1f", m.Chapters[0].Score)
		}
	})
}

func TestFormatHitMapShort(t *testing.T) {
	defs := []ChapterDef{
		{
			Number:    1,
			Title:     "test",
			BeatType:  "meeting",
			VolumeNum: 1,
		},
		{
			Number:    14,
			Title:     "decisive",
			BeatType:  "decisive_miss",
			VolumeNum: 2,
		},
	}

	chapters := []string{
		"normal prose here",
		"",
	}

	m := BuildReaderHitMap(NovelQualityReport{}, defs, chapters, nil)
	if m == nil {
		t.Fatal("BuildReaderHitMap returned nil")
	}

	output := FormatHitMapShort(m)
	if output == "" {
		t.Fatal("expected non-empty format output")
	}
	if !strings.Contains(output, m.Version) {
		t.Errorf("expected output to contain version %q", m.Version)
	}
	if !strings.Contains(output, "ch01") || !strings.Contains(output, "ch14") {
		t.Errorf("expected output to contain chapter entries")
	}
}

func TestGenerateGapAnalysis(t *testing.T) {
	t.Run("missing pain point with low embodiment", func(t *testing.T) {
		analysis := generateGapAnalysis(
			ChapterDef{Number: 14, BeatType: "decisive_miss"},
			30, 0.3,
			[]HitCategory{},
			[]HitCategory{HitPainPoint},
			80,
		)
		if !strings.Contains(analysis, "应该发疼但未命中") {
			t.Errorf("expected '应该发疼但未命中' in gap analysis, got %q", analysis)
		}
	})

	t.Run("high explanation ratio produces tell-not-show warning", func(t *testing.T) {
		analysis := generateGapAnalysis(
			ChapterDef{Number: 1},
			40, 0.7,
			[]HitCategory{},
			nil,
			50,
		)
		if !strings.Contains(analysis, "偏向解释") {
			t.Errorf("expected '偏向解释' in gap analysis, got %q", analysis)
		}
	})

	t.Run("immersion break present generates warning", func(t *testing.T) {
		analysis := generateGapAnalysis(
			ChapterDef{Number: 1},
			50, 0.3,
			[]HitCategory{HitImmersionBreak},
			nil,
			50,
		)
		if !strings.Contains(analysis, "出戏点") {
			t.Errorf("expected '出戏点' in gap analysis, got %q", analysis)
		}
	})
}

func containsHitCategory(slice []HitCategory, target HitCategory) bool {
	for _, c := range slice {
		if c == target {
			return true
		}
	}
	return false
}

func TestFormatHitMapShort_Nil(t *testing.T) {
	output := FormatHitMapShort(nil)
	if output == "" {
		t.Fatal("expected non-empty output for nil input")
	}
	if output != "Reader Hit Map: no data\n" {
		t.Errorf("expected nil message, got %q", output)
	}
}
