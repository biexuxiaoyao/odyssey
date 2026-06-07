package noveldomain

import (
	"encoding/json"
	"strings"
	"testing"
)

// ── BuildChapterPromiseHints unit tests ──

func TestBuildChapterPromiseHints_Setup(t *testing.T) {
	plan := &NovelPromisePlan{
		Promises: []NovelPromise{
			{
				PromiseID:          "italy",
				Description:        "信上说等我病好了跟你去意大利",
				CreatedChapter:     6,
				ExpectedResolution: 23,
				PromiseType:        "plot",
				Weight:             0.85,
			},
		},
	}
	hints := BuildChapterPromiseHints(plan, 6)
	if len(hints) == 0 {
		t.Fatal("expected hints for ch6 (setup), got none")
	}
	found := false
	for _, h := range hints {
		if strings.Contains(h, "promise setup") && strings.Contains(h, "italy") && strings.Contains(h, "high-weight") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected setup hint with italy/high-weight, got: %v", hints)
	}
}

func TestBuildChapterPromiseHints_Payoff(t *testing.T) {
	plan := &NovelPromisePlan{
		Promises: []NovelPromise{
			{
				PromiseID:          "italy",
				Description:        "信上说等我病好了跟你去意大利",
				CreatedChapter:     6,
				ExpectedResolution: 23,
				PromiseType:        "plot",
				Weight:             0.85,
			},
		},
	}
	hints := BuildChapterPromiseHints(plan, 23)
	if len(hints) == 0 {
		t.Fatal("expected hints for ch23 (payoff), got none")
	}
	found := false
	for _, h := range hints {
		if strings.Contains(h, "promise payoff") && strings.Contains(h, "italy") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected payoff hint, got: %v", hints)
	}
}

func TestBuildChapterPromiseHints_ForceBehavior(t *testing.T) {
	plan := &NovelPromisePlan{
		ForceArcs: []NovelForceArc{
			{
				ForceID: "jiang_ci_fear",
				Name:    "江辞的负担恐惧",
				Behaviors: []NovelForceBehavior{
					{Chapter: 8, Description: "退出她的生活"},
				},
			},
		},
	}
	hints := BuildChapterPromiseHints(plan, 8)
	if len(hints) == 0 {
		t.Fatal("expected hints for ch8 (force behavior), got none")
	}
	found := false
	for _, h := range hints {
		if strings.Contains(h, "force behavior") && strings.Contains(h, "jiang_ci_fear") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected force behavior hint, got: %v", hints)
	}
}

func TestBuildChapterPromiseHints_ForceResolution(t *testing.T) {
	plan := &NovelPromisePlan{
		ForceArcs: []NovelForceArc{
			{
				ForceID:           "jiang_ci_fear",
				Name:              "江辞的负担恐惧",
				Description:       "核心信念'我会拖慢她'",
				ResolutionChapter: 21,
				ResolveType:       "exhaust",
			},
		},
	}
	hints := BuildChapterPromiseHints(plan, 21)
	if len(hints) == 0 {
		t.Fatal("expected hints for ch21 (force resolution), got none")
	}
	found := false
	for _, h := range hints {
		if strings.Contains(h, "force resolution") && strings.Contains(h, "jiang_ci_fear") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected force resolution hint, got: %v", hints)
	}
}

func TestBuildChapterPromiseHints_HighWeight(t *testing.T) {
	plan := &NovelPromisePlan{
		Promises: []NovelPromise{
			{
				PromiseID:          "scent_milan",
				Description:        "药味核心感官",
				CreatedChapter:     1,
				ExpectedResolution: 22,
				Weight:             1.0,
			},
			{
				PromiseID:          "broken_umbrella",
				Description:        "歪骨伞",
				CreatedChapter:     2,
				ExpectedResolution: 21,
				Weight:             0.6,
			},
		},
	}
	hints := BuildChapterPromiseHints(plan, 22)
	foundHigh := false
	foundNormal := false
	for _, h := range hints {
		if strings.Contains(h, "high-weight") {
			foundHigh = true
		}
		if strings.Contains(h, "scent_milan") {
			foundNormal = true
		}
	}
	if !foundHigh {
		t.Fatal("expected high-weight tag for weight >= 0.8 promise, got none")
	}
	if !foundNormal {
		t.Fatal("expected hint for scent_milan in ch22 payoff, got none")
	}
}

func TestBuildChapterPromiseHints_FallbackIDs(t *testing.T) {
	// Force arc with empty ForceID, should fall back to Name
	plan1 := &NovelPromisePlan{
		ForceArcs: []NovelForceArc{
			{
				ForceID:           "",
				Name:              "江辞的负担恐惧",
				ResolutionChapter: 21,
			},
		},
	}
	hints1 := BuildChapterPromiseHints(plan1, 21)
	if len(hints1) == 0 {
		t.Fatal("expected hints for fallback force arc with name")
	}
	if !strings.Contains(hints1[0], "江辞的负担恐惧") {
		t.Fatalf("expected fallback to name, got: %s", hints1[0])
	}

	// Force arc with both empty, should use <unnamed_force_arc>
	plan2 := &NovelPromisePlan{
		ForceArcs: []NovelForceArc{
			{
				ForceID:           "",
				Name:              "",
				ResolutionChapter: 21,
				Description:       "some description",
			},
		},
	}
	hints2 := BuildChapterPromiseHints(plan2, 21)
	if len(hints2) == 0 {
		t.Fatal("expected hints for unnamed force arc")
	}
	if !strings.Contains(hints2[0], "unnamed_force_arc") {
		t.Fatalf("expected <unnamed_force_arc> fallback, got: %s", hints2[0])
	}

	// Promise with empty promise_id, should fall back to first 24 chars of description
	plan3 := &NovelPromisePlan{
		Promises: []NovelPromise{
			{
				PromiseID:          "",
				Description:        "这是一个很长的承诺描述超过24个字需要被截断测试",
				CreatedChapter:     1,
				ExpectedResolution: 22,
				Weight:             0.5,
			},
		},
	}
	hints3 := BuildChapterPromiseHints(plan3, 1)
	if len(hints3) == 0 {
		t.Fatal("expected hints for promise with empty ID")
	}
	if !strings.Contains(hints3[0], "这是一个很长的承诺描述超过24个字需要") {
		t.Fatalf("expected fallback to truncated description, got: %s", hints3[0])
	}
}

func TestBuildChapterPromiseHints_NilPlan(t *testing.T) {
	hints := BuildChapterPromiseHints(nil, 6)
	if hints != nil {
		t.Fatal("expected nil hints for nil plan")
	}
}

func TestBuildChapterPromiseHints_NoMatch(t *testing.T) {
	plan := &NovelPromisePlan{
		Promises: []NovelPromise{
			{
				PromiseID:          "italy",
				CreatedChapter:     6,
				ExpectedResolution: 23,
			},
		},
	}
	hints := BuildChapterPromiseHints(plan, 99)
	if len(hints) != 0 {
		t.Fatalf("expected no hints for non-matching chapter, got %d", len(hints))
	}
}

func TestBuildChapterPromiseHints_MultipleHints(t *testing.T) {
	plan := &NovelPromisePlan{
		Promises: []NovelPromise{
			{
				PromiseID:          "italy",
				Description:        "信上说等我病好了跟你去意大利",
				CreatedChapter:     6,
				ExpectedResolution: 23,
				Weight:             0.85,
			},
			{
				PromiseID:          "diary",
				Description:        "日记本上的歌词",
				CreatedChapter:     5,
				ExpectedResolution: 24,
				Weight:             0.75,
			},
		},
		ForceArcs: []NovelForceArc{
			{
				ForceID:           "jiang_ci_fear",
				Name:              "江辞的负担恐惧",
				Description:       "核心信念",
				ResolutionChapter: 21,
				Behaviors: []NovelForceBehavior{
					{Chapter: 21, Description: "临死前烧了一个铁盒子"},
				},
			},
		},
	}
	// Ch21: force resolution + force behavior, but no promises
	hints := BuildChapterPromiseHints(plan, 21)
	if len(hints) < 2 {
		t.Fatalf("expected at least 2 hints for ch21, got %d: %v", len(hints), hints)
	}
}

// ── JSON omitempty validation ──

func TestRevisionPromptBundleJSON_OmitEmpty(t *testing.T) {
	bundle := RevisionPromptBundle{
		Version:    "test",
		Order:      1,
		Chapter:    6,
		Title:      "test",
		PromptText: "test",
	}
	data, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "promise_plan_hints") {
		t.Fatal("promise_plan_hints should be omitted when empty")
	}
}

func TestRevisionRepairPackageJSON_OmitEmpty(t *testing.T) {
	pkg := RevisionRepairPackage{
		Version:   "test",
		PackageID: "test",
	}
	data, err := json.Marshal(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "promise_plan_hints") {
		t.Fatal("promise_plan_hints should be omitted when empty")
	}
}

// ── Real promise_plan.json smoke test ──

func TestBuildChapterPromiseHints_RealShape(t *testing.T) {
	compiledDir := realPromisePlanCompiledDir(t)
	if compiledDir == "" {
		t.Skip("real compiled data not available")
	}
	plan := LoadPromisePlan(compiledDir)
	if plan == nil {
		t.Skip("promise_plan.json not found")
	}

	// Ch6: italy setup
	hints6 := BuildChapterPromiseHints(plan, 6)
	if len(hints6) == 0 {
		t.Error("expected hints for ch6 (italy setup)")
	} else {
		t.Logf("ch6 hints: %v", hints6)
	}

	// Ch8: jiang_ci_fear behavior
	hints8 := BuildChapterPromiseHints(plan, 8)
	if len(hints8) == 0 {
		t.Error("expected hints for ch8 (jiang_ci_fear behavior)")
	} else {
		t.Logf("ch8 hints: %v", hints8)
	}

	// Ch21: force resolution + behavior
	hints21 := BuildChapterPromiseHints(plan, 21)
	if len(hints21) == 0 {
		t.Error("expected hints for ch21 (force resolution + behavior)")
	} else {
		t.Logf("ch21 hints: %v", hints21)
	}

	// Ch22: scent_milan payoff
	hints22 := BuildChapterPromiseHints(plan, 22)
	if len(hints22) == 0 {
		t.Error("expected hints for ch22 (scent_milan payoff)")
	} else {
		t.Logf("ch22 hints: %v", hints22)
	}

	// Ch23: italy payoff
	hints23 := BuildChapterPromiseHints(plan, 23)
	if len(hints23) == 0 {
		t.Error("expected hints for ch23 (italy payoff)")
	} else {
		t.Logf("ch23 hints: %v", hints23)
	}

	// Ch24: diary + medicine_box payoff + multiple force resolutions
	hints24 := BuildChapterPromiseHints(plan, 24)
	if len(hints24) == 0 {
		t.Error("expected hints for ch24 (multiple payoffs + resolutions)")
	} else {
		t.Logf("ch24 hints: %v", hints24)
	}
}
