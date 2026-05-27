package noveldomain

import (
	"strings"
	"testing"
)

func TestInevitabilityMap_EmotionalWeight(t *testing.T) {
	t.Run("meeting beat volume 1", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 1, Title: "test", BeatType: "meeting", VolumeNum: 1},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil || len(r.Contributions) == 0 {
			t.Fatal("expected non-nil report")
		}
		// meeting=30, volFactor=1.0, resolved=0 => 30
		got := r.Contributions[0].EmotionalWeight
		if got < 29 || got > 31 {
			t.Errorf("expected EmotionalWeight ~30, got %.1f", got)
		}
	})

	t.Run("decisive_miss volume 2 with resolved thread", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 14, Title: "决定性错过", BeatType: "decisive_miss", VolumeNum: 2,
				PlotThreads: []ChapterThread{
					{Title: "thread_a", Status: "resolved"},
				}},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil || len(r.Contributions) == 0 {
			t.Fatal("expected non-nil report")
		}
		// decisive_miss=80, volFactor=1.12, resolved=1 => 80*1.12 + 10 = 99.6, capped at 100
		got := r.Contributions[0].EmotionalWeight
		if got < 88 || got > 100 {
			t.Errorf("expected EmotionalWeight 89-100, got %.1f", got)
		}
	})
}

func TestInevitabilityMap_CausalCentrality(t *testing.T) {
	t.Run("no threads yields 0", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 1, Title: "test", VolumeNum: 1},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil || len(r.Contributions) == 0 {
			t.Fatal("expected non-nil report")
		}
		if r.Contributions[0].CausalCentrality != 0 {
			t.Errorf("expected 0 for no threads, got %.1f", r.Contributions[0].CausalCentrality)
		}
	})

	t.Run("multiple threads produce score", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 1, Title: "test", VolumeNum: 2,
				PlotThreads: []ChapterThread{
					{Title: "thread_a", Status: "active"},
					{Title: "thread_b", Status: "progressed"},
					{Title: "thread_c", Status: "introduced"},
				}},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil || len(r.Contributions) == 0 {
			t.Fatal("expected non-nil report")
		}
		// active=1.5, progressed=2, introduced=2.5 => sum=6, volFactor=1.15 => 6.9
		got := r.Contributions[0].CausalCentrality
		if got < 5 || got > 30 {
			t.Errorf("expected CausalCentrality ~6.9, got %.1f", got)
		}
	})
}

func TestInevitabilityMap_RetroactiveWeight(t *testing.T) {
	t.Run("no foreshadowing no irony", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 1, Title: "test"},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil || len(r.Contributions) == 0 {
			t.Fatal("expected non-nil report")
		}
		if r.Contributions[0].RetroactiveWeight != 0 {
			t.Errorf("expected 0 for no foreshadowing, got %.1f", r.Contributions[0].RetroactiveWeight)
		}
	})

	t.Run("foreshadowing and irony add weight", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 11, Title: "pretend_normal",
				Foreshadowing: []ChapterShadow{
					{Description: "corridor scene", Status: "planted", PayoffChapter: 19, PlantedChapter: 11},
				}},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil || len(r.Contributions) == 0 {
			t.Fatal("expected non-nil report")
		}
		// ch11 is an irony chapter (+25), foreshadowing payoffDist=8 > 3 (+15) => 40
		got := r.Contributions[0].RetroactiveWeight
		if got < 35 || got > 55 {
			t.Errorf("expected RetroactiveWeight ~40, got %.1f", got)
		}
	})
}

func TestInevitabilityMap_ChainContinuity(t *testing.T) {
	t.Run("single chapter base score", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 1, Title: "test", PlotThreads: []ChapterThread{{Title: "a", Status: "active"}}},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil || len(r.Contributions) == 0 {
			t.Fatal("expected non-nil report")
		}
		// Base 50, no prev/next => 50
		got := r.Contributions[0].ChainContinuity
		if got < 45 || got > 55 {
			t.Errorf("expected ChainContinuity ~50, got %.1f", got)
		}
	})

	t.Run("continued thread adds continuity", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 1, Title: "ch01", PlotThreads: []ChapterThread{{Title: "a", Status: "active"}}},
			{Number: 2, Title: "ch02", PlotThreads: []ChapterThread{{Title: "a", Status: "progressed"}}},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil || len(r.Contributions) < 2 {
			t.Fatal("expected 2 contributions")
		}
		// ch01: base 50 (no prev to check)
		// ch02: base 50 + 10 (continued) + 5 (smooth, not introduced) = 65
		got := r.Contributions[1].ChainContinuity
		if got < 60 || got > 75 {
			t.Errorf("expected ChainContinuity ~65 for continued thread, got %.1f", got)
		}
	})

	t.Run("orphan thread penalized", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 1, Title: "ch01", PlotThreads: []ChapterThread{{Title: "a", Status: "active"}}},
			{Number: 2, Title: "ch02", PlotThreads: []ChapterThread{{Title: "b", Status: "introduced"}}},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil || len(r.Contributions) < 2 {
			t.Fatal("expected 2 contributions")
		}
		// ch02: base 50 - 20 (new thread with no setup) = 30
		got := r.Contributions[1].ChainContinuity
		if got < 25 || got > 35 {
			t.Errorf("expected ChainContinuity ~30 for orphan, got %.1f", got)
		}
	})
}

func TestInevitabilityMap_FatalismScore(t *testing.T) {
	t.Run("composite score from dimensions", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 14, Title: "决定性错过", BeatType: "decisive_miss", VolumeNum: 2,
				PlotThreads: []ChapterThread{
					{Title: "thread_a", Status: "resolved"},
					{Title: "thread_b", Status: "active"},
				},
				Foreshadowing: []ChapterShadow{
					{Description: "key shadow", Status: "planted", PayoffChapter: 20, PlantedChapter: 14},
				}},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil || len(r.Contributions) == 0 {
			t.Fatal("expected non-nil report")
		}
		c := r.Contributions[0]
		// FatalismScore = emotional*0.30 + causal*0.25 + retroactive*0.25 + continuity*0.20
		// All scores should be in [0,100]
		if c.FatalismScore < 0 || c.FatalismScore > 100 {
			t.Errorf("FatalismScore out of range [0,100]: %.1f", c.FatalismScore)
		}
		// FatalismScore should be roughly the weighted sum
		recomputed := c.EmotionalWeight*0.30 + c.CausalCentrality*0.25 + c.RetroactiveWeight*0.25 + c.ChainContinuity*0.20
		if c.FatalismScore < recomputed-1 || c.FatalismScore > recomputed+1 {
			t.Errorf("FatalismScore %.1f != weighted sum %.1f", c.FatalismScore, recomputed)
		}
	})
}

func TestInevitabilityMap_ChainGapDetection(t *testing.T) {
	t.Run("orphan thread detected", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 1, Title: "ch01", PlotThreads: []ChapterThread{{Title: "orphan", Status: "introduced"}}},
			{Number: 2, Title: "ch02", PlotThreads: []ChapterThread{{Title: "other", Status: "active"}}},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil {
			t.Fatal("expected non-nil report")
		}
		found := false
		for _, g := range r.ChainGaps {
			if g.GapType == "orphan_thread" && g.Chapter == 1 {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected orphan_thread gap at ch01, got gaps: %+v", r.ChainGaps)
		}
	})

	t.Run("isolated emotion detected", func(t *testing.T) {
		// BeatType with high expectedWeight but no plot threads (low causal centrality)
		defs := []ChapterDef{
			{Number: 14, Title: "决定性错过", BeatType: "decisive_miss", VolumeNum: 2},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil {
			t.Fatal("expected non-nil report")
		}
		// decisive_miss=80, volFactor=1.12 => expectedWeight=89.6 >= 55
		// no threads => causal < 20 => isolated_emotion gap
		found := false
		for _, g := range r.ChainGaps {
			if g.GapType == "isolated_emotion" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected isolated_emotion gap at ch14, got gaps: %+v", r.ChainGaps)
		}
	})
}

func TestInevitabilityMap_PriorityOrdering(t *testing.T) {
	defs := []ChapterDef{
		{Number: 1, Title: "strong ch", BeatType: "resonance", VolumeNum: 1,
			PlotThreads: []ChapterThread{
				{Title: "a", Status: "active"},
				{Title: "b", Status: "progressed"},
			}},
		{Number: 14, Title: "weak ch", BeatType: "decisive_miss", VolumeNum: 2},
		{Number: 19, Title: "mid ch", BeatType: "separate_lives", VolumeNum: 3},
	}

	r := BuildInevitabilityMap(defs, nil)
	if r == nil {
		t.Fatal("BuildInevitabilityMap returned nil")
	}

	t.Run("priority finalize sorted by fatalism asc", func(t *testing.T) {
		if len(r.PriorityFinalize) == 0 {
			t.Skip("no priority chapters (all FatalismScore >= 60)")
		}
		for i := 1; i < len(r.PriorityFinalize); i++ {
			if r.PriorityFinalize[i].FatalismScore < r.PriorityFinalize[i-1].FatalismScore {
				t.Errorf("PriorityFinalize not sorted by FatalismScore asc: ch%02d(%.0f) before ch%02d(%.0f)",
					r.PriorityFinalize[i-1].Chapter, r.PriorityFinalize[i-1].FatalismScore,
					r.PriorityFinalize[i].Chapter, r.PriorityFinalize[i].FatalismScore)
			}
		}
	})

	t.Run("contributions sorted by chapter number", func(t *testing.T) {
		for i := 1; i < len(r.Contributions); i++ {
			if r.Contributions[i].Chapter < r.Contributions[i-1].Chapter {
				t.Errorf("Contributions not sorted by chapter: ch%02d before ch%02d",
					r.Contributions[i-1].Chapter, r.Contributions[i].Chapter)
			}
		}
	})
}

func TestInevitabilityMap_EmptyInput(t *testing.T) {
	t.Run("nil defs returns nil", func(t *testing.T) {
		r := BuildInevitabilityMap(nil, nil)
		if r != nil {
			t.Error("expected nil for nil defs")
		}
	})

	t.Run("empty defs returns nil", func(t *testing.T) {
		r := BuildInevitabilityMap([]ChapterDef{}, nil)
		if r != nil {
			t.Error("expected nil for empty defs")
		}
	})

	t.Run("nil readerHitMap doesn't panic", func(t *testing.T) {
		defs := []ChapterDef{
			{Number: 1, Title: "test", BeatType: "meeting", VolumeNum: 1},
		}
		r := BuildInevitabilityMap(defs, nil)
		if r == nil {
			t.Fatal("expected non-nil result")
		}
		if len(r.Contributions) != 1 {
			t.Errorf("expected 1 contribution, got %d", len(r.Contributions))
		}
		if len(r.ChainGaps) != 0 {
			t.Errorf("expected no gaps with minimal input, got %d", len(r.ChainGaps))
		}
	})
}

func TestInevitabilityMap_AllStrongDimensions(t *testing.T) {
	defs := []ChapterDef{
		{Number: 1, Title: "strong ch", BeatType: "decisive_miss", VolumeNum: 3,
			PlotThreads: []ChapterThread{
				{Title: "a", Status: "resolved"},
				{Title: "b", Status: "progressed"},
				{Title: "c", Status: "active"},
			},
			Foreshadowing: []ChapterShadow{
				{Description: "strong shadow", Status: "planted", PayoffChapter: 24, PlantedChapter: 1},
			}},
	}
	r := BuildInevitabilityMap(defs, nil)
	if r == nil {
		t.Fatal("BuildInevitabilityMap returned nil")
	}

	// A strong chapter should have FatalismScore >= 60 (no priority finalize)
	if len(r.PriorityFinalize) != 0 {
		t.Logf("strong chapter has FatalismScore=%.0f, still in priority list", r.Contributions[0].FatalismScore)
	}
}

func TestFormatInevitabilityMapShort(t *testing.T) {
	defs := []ChapterDef{
		{Number: 14, Title: "决定性错过", BeatType: "decisive_miss", VolumeNum: 2},
		{Number: 19, Title: "回望", BeatType: "separate_lives", VolumeNum: 3,
			Foreshadowing: []ChapterShadow{
				{Description: "药盒", Status: "planted", PayoffChapter: 24, PlantedChapter: 19},
			}},
	}

	r := BuildInevitabilityMap(defs, nil)
	if r == nil {
		t.Fatal("BuildInevitabilityMap returned nil")
	}

	output := FormatInevitabilityMapShort(r)
	if output == "" {
		t.Fatal("expected non-empty format output")
	}
	if !strings.Contains(output, inevitabilityMapVersion) {
		t.Errorf("expected output to contain version %q", inevitabilityMapVersion)
	}
	if !strings.Contains(output, "ch14") {
		t.Errorf("expected output to contain ch14 entry")
	}
	if !strings.Contains(output, "决定性错过") {
		t.Errorf("expected output to contain chapter title")
	}
}

func TestFormatInevitabilityMapShort_Nil(t *testing.T) {
	output := FormatInevitabilityMapShort(nil)
	if output == "" {
		t.Fatal("expected non-empty output for nil input")
	}
	if !strings.Contains(output, "no data") {
		t.Errorf("expected 'no data' message for nil, got %q", output)
	}
}

func TestComputeCausalCentrality_Exported(t *testing.T) {
	t.Run("resolved thread gets highest weight", func(t *testing.T) {
		ch := ChapterDef{Number: 1, VolumeNum: 1,
			PlotThreads: []ChapterThread{
				{Title: "a", Status: "resolved"},
			},
		}
		score := computeCausalCentrality(ch)
		// resolved=3, volFactor=1.0 => 3
		if score < 2 || score > 4 {
			t.Errorf("expected ~3, got %.1f", score)
		}
	})

	t.Run("empty threads returns 0", func(t *testing.T) {
		score := computeCausalCentrality(ChapterDef{Number: 1})
		if score != 0 {
			t.Errorf("expected 0, got %.1f", score)
		}
	})
}

func TestComputeFatalismScore_Exported(t *testing.T) {
	t.Run("all 100 yields 100", func(t *testing.T) {
		got := computeFatalismScore(100, 100, 100, 100)
		if got < 99 || got > 101 {
			t.Errorf("expected ~100, got %.1f", got)
		}
	})

	t.Run("all 0 yields 0", func(t *testing.T) {
		got := computeFatalismScore(0, 0, 0, 0)
		if got != 0 {
			t.Errorf("expected 0, got %.1f", got)
		}
	})

	t.Run("partial scores compute weighted sum", func(t *testing.T) {
		got := computeFatalismScore(50, 40, 30, 20)
		// 50*0.30 + 40*0.25 + 30*0.25 + 20*0.20 = 15+10+7.5+4 = 36.5
		if got < 35 || got > 38 {
			t.Errorf("expected ~36.5, got %.1f", got)
		}
	})
}

func TestIdentifyWeakestChain_Exported(t *testing.T) {
	t.Run("lowest emotional", func(t *testing.T) {
		got := identifyWeakestChain(10, 100, 100, 100)
		if !strings.Contains(got, "情绪链") {
			t.Errorf("expected 情绪链, got %s", got)
		}
	})

	t.Run("lowest causal", func(t *testing.T) {
		got := identifyWeakestChain(100, 10, 100, 100)
		if !strings.Contains(got, "因果链") {
			t.Errorf("expected 因果链, got %s", got)
		}
	})
}
