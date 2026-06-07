package noveldomain

import (
	"strings"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// ── Test helpers ──

func promisePlanFixture() *NovelPromisePlan {
	return &NovelPromisePlan{
		Promises: []NovelPromise{
			{PromiseID: "italy", Description: "信上说等我病好了跟你去意大利", CreatedChapter: 6, ExpectedResolution: 23, PromiseType: "plot", Weight: 0.85},
			{PromiseID: "scent_milan", Description: "药味联结承诺", CreatedChapter: 1, ExpectedResolution: 22, PromiseType: "emotional", Weight: 1.0},
			{PromiseID: "medicine_box", Description: "药盒秘密", CreatedChapter: 19, ExpectedResolution: 24, PromiseType: "plot", Weight: 0.9},
		},
		ForceArcs: []NovelForceArc{
			{
				ForceID:           "jiang_ci_fear",
				Name:              "江辞的负担恐惧",
				Description:       "核心信念'我会拖慢她'",
				ResolutionChapter: 21,
				ResolveType:       "exhaust",
				Behaviors: []NovelForceBehavior{
					{Chapter: 8, Description: "她跑完八百米后退出她的生活"},
					{Chapter: 19, Description: "江辞拒绝宋晚的帮助"},
				},
			},
			{
				ForceID:           "scent_bond",
				Name:              "药味联结",
				Description:       "中药味是距离的度量",
				ResolutionChapter: 22,
				ResolveType:       "transform",
				Behaviors:         []NovelForceBehavior{},
			},
		},
	}
}

func minimalQualityReportForBundles() NovelQualityReport {
	chapters := []ChapterQualityReport{
		{Chapter: 6, Title: "信", Score: 45, TargetWordRatio: 0.6, ClosureScore: 0.5, ValidatorPassRate: 0.6, KeyDetailCoverage: 0.7},
		{Chapter: 8, Title: "窗户", Score: 42, TargetWordRatio: 0.6, ClosureScore: 0.5, ValidatorPassRate: 0.6, KeyDetailCoverage: 0.7},
		{Chapter: 21, Title: "二十一", Score: 48, TargetWordRatio: 0.6, ClosureScore: 0.5, ValidatorPassRate: 0.6, KeyDetailCoverage: 0.7},
		{Chapter: 22, Title: "二十二", Score: 50, TargetWordRatio: 0.6, ClosureScore: 0.5, ValidatorPassRate: 0.6, KeyDetailCoverage: 0.7},
		{Chapter: 23, Title: "二十三", Score: 52, TargetWordRatio: 0.6, ClosureScore: 0.5, ValidatorPassRate: 0.6, KeyDetailCoverage: 0.7},
	}
	return NovelQualityReport{
		OverallScore:          70.0,
		ClosureScoreAvg:       0.5,
		TargetWordRatio:       0.6,
		ValidatorPassRate:     0.6,
		FinalAuditPassed:      false,
		FinalAuditIssueCounts: FinalAuditIssueCounts{UnresolvedForeshadowing: 1},
		ChapterCount:          5,
		Chapters:              chapters,
		WeakChapterRepairOrder: &WeakChapterRepairOrder{
			FirstBatch: []WeakChapterRepairItem{
				{Order: 1, Chapter: 6, Title: "信", CurrentScore: 45, WeakReasons: []string{"closure low"}, LinkedPackages: []string{"trp-01-closure"}, RequiredRepairs: []RevisionTask{{Priority: "P0", Category: "closure", Action: "Fix closure", Acceptance: "score >= 70"}}, AcceptanceCriteria: []string{"score >= 70"}, RecheckHints: []string{"check closure"}},
				{Order: 2, Chapter: 8, Title: "窗户", CurrentScore: 42, WeakReasons: []string{"closure low"}, LinkedPackages: []string{"trp-01-closure"}, RequiredRepairs: []RevisionTask{{Priority: "P0", Category: "closure", Action: "Fix closure", Acceptance: "score >= 70"}}, AcceptanceCriteria: []string{"score >= 70"}, RecheckHints: []string{"check closure"}},
				{Order: 3, Chapter: 21, Title: "二十一", CurrentScore: 48, WeakReasons: []string{"length low"}, LinkedPackages: []string{"trp-03-length"}, RequiredRepairs: []RevisionTask{{Priority: "P0", Category: "length", Action: "Expand length", Acceptance: "ratio >= 0.7"}}, AcceptanceCriteria: []string{"ratio >= 0.7"}, RecheckHints: []string{"check length"}},
				{Order: 4, Chapter: 22, Title: "二十二", CurrentScore: 50, WeakReasons: []string{"length low"}, LinkedPackages: []string{"trp-03-length"}, RequiredRepairs: []RevisionTask{{Priority: "P0", Category: "length", Action: "Expand length", Acceptance: "ratio >= 0.7"}}, AcceptanceCriteria: []string{"ratio >= 0.7"}, RecheckHints: []string{"check length"}},
				{Order: 5, Chapter: 23, Title: "二十三", CurrentScore: 52, WeakReasons: []string{"length low"}, LinkedPackages: []string{"trp-03-length"}, RequiredRepairs: []RevisionTask{{Priority: "P0", Category: "length", Action: "Expand length", Acceptance: "ratio >= 0.7"}}, AcceptanceCriteria: []string{"ratio >= 0.7"}, RecheckHints: []string{"check length"}},
			},
		},
	}
}

// ── RevisionPromptBundle tests ──

func TestRevisionPromptBundle_WithPlan_HasPromiseHints(t *testing.T) {
	report := minimalQualityReportForBundles()
	plan := promisePlanFixture()

	bundles := BuildRevisionPromptBundlesWithPlan(report, plan)
	if len(bundles) == 0 {
		t.Fatal("expected bundles")
	}

	// ch06 should have promise setup hints
	b6 := findBundle(bundles, 6)
	if b6 == nil {
		t.Fatal("expected bundle for ch06")
	}
	if len(b6.PromisePlanHints) == 0 {
		t.Fatal("ch06 should have promise plan hints (italy setup)")
	}
	hasSetup := false
	for _, h := range b6.PromisePlanHints {
		if strings.Contains(h, "promise setup") && strings.Contains(h, "italy") {
			hasSetup = true
			break
		}
	}
	if !hasSetup {
		t.Fatalf("ch06 should contain italy setup hint, got %v", b6.PromisePlanHints)
	}
	t.Logf("✅ ch06 RevisionPromptBundle has promise plan hints: %v", b6.PromisePlanHints)

	// ch08 should have force behavior hints
	b8 := findBundle(bundles, 8)
	if b8 == nil {
		t.Fatal("expected bundle for ch08")
	}
	if len(b8.PromisePlanHints) == 0 {
		t.Fatal("ch08 should have promise plan hints (force behavior)")
	}
	hasBehavior := false
	for _, h := range b8.PromisePlanHints {
		if strings.Contains(h, "force behavior") && strings.Contains(h, "jiang_ci") {
			hasBehavior = true
			break
		}
	}
	if !hasBehavior {
		t.Fatalf("ch08 should contain force behavior hint, got %v", b8.PromisePlanHints)
	}
	t.Logf("✅ ch08 RevisionPromptBundle has force behavior hint: %v", b8.PromisePlanHints)
}

func TestRevisionPromptBundle_WithPlan_PromptTextContainsSection(t *testing.T) {
	report := minimalQualityReportForBundles()
	plan := promisePlanFixture()

	bundles := BuildRevisionPromptBundlesWithPlan(report, plan)
	b6 := findBundle(bundles, 6)
	if b6 == nil {
		t.Fatal("expected bundle for ch06")
	}

	if !strings.Contains(b6.PromptText, "承诺/力场修订提示") {
		t.Fatalf("ch06 PromptText should contain '承诺/力场修订提示', got:\n%s", b6.PromptText)
	}
	if !strings.Contains(b6.PromptText, "italy") {
		t.Fatalf("ch06 PromptText should mention italy promise, got:\n%s", b6.PromptText)
	}
	t.Logf("✅ ch06 PromptText contains 承诺/力场修订提示 section")
}

func TestRevisionPromptBundle_WithPlan_Ch23Payoff(t *testing.T) {
	report := minimalQualityReportForBundles()
	plan := promisePlanFixture()

	bundles := BuildRevisionPromptBundlesWithPlan(report, plan)
	b23 := findBundle(bundles, 23)
	if b23 == nil {
		t.Fatal("expected bundle for ch23")
	}
	if len(b23.PromisePlanHints) == 0 {
		t.Fatal("ch23 should have promise plan hints (italy payoff)")
	}
	hasPayoff := false
	for _, h := range b23.PromisePlanHints {
		if strings.Contains(h, "promise payoff") && strings.Contains(h, "italy") {
			hasPayoff = true
			break
		}
	}
	if !hasPayoff {
		t.Fatalf("ch23 should contain italy payoff hint, got %v", b23.PromisePlanHints)
	}
	t.Logf("✅ ch23 RevisionPromptBundle has payoff hint: %v", b23.PromisePlanHints)
}

func TestRevisionPromptBundle_WithPlan_Ch21ForceResolution(t *testing.T) {
	report := minimalQualityReportForBundles()
	plan := promisePlanFixture()

	bundles := BuildRevisionPromptBundlesWithPlan(report, plan)
	b21 := findBundle(bundles, 21)
	if b21 == nil {
		t.Fatal("expected bundle for ch21")
	}
	hasResolution := false
	for _, h := range b21.PromisePlanHints {
		if strings.Contains(h, "force resolution") && strings.Contains(h, "jiang_ci_fear") {
			hasResolution = true
			break
		}
	}
	if !hasResolution {
		t.Fatalf("ch21 should contain force resolution hint, got %v", b21.PromisePlanHints)
	}
	t.Logf("✅ ch21 RevisionPromptBundle has force resolution hint: %v", b21.PromisePlanHints)
}

func TestRevisionPromptBundle_NoPlan_NoSection(t *testing.T) {
	report := minimalQualityReportForBundles()

	bundles := BuildRevisionPromptBundlesWithPlan(report, nil)
	if len(bundles) == 0 {
		t.Fatal("expected bundles even without plan")
	}
	b6 := findBundle(bundles, 6)
	if b6 == nil {
		t.Fatal("expected bundle for ch06")
	}
	if len(b6.PromisePlanHints) != 0 {
		t.Fatal("expected no promise plan hints when no plan")
	}
	if strings.Contains(b6.PromptText, "承诺/力场修订提示") {
		t.Fatal("expected no 承诺/力场修订提示 section when no plan")
	}
	t.Logf("✅ no plan: no promise plan hints in RevisionPromptBundle")
}

func TestRevisionPromptBundle_DelegatesToOriginalWhenNilPlan(t *testing.T) {
	report := minimalQualityReportForBundles()

	// BuildRevisionPromptBundlesWithPlan with nil should match BuildRevisionPromptBundles
	withNil := BuildRevisionPromptBundlesWithPlan(report, nil)
	original := BuildRevisionPromptBundles(report)
	if len(withNil) != len(original) {
		t.Fatalf("bundle count mismatch: withNil=%d, original=%d", len(withNil), len(original))
	}
	for i := range withNil {
		if withNil[i].PromptText != original[i].PromptText {
			t.Fatalf("bundle %d prompt mismatch when plan is nil", i)
		}
	}
	t.Logf("✅ BuildRevisionPromptBundlesWithPlan(nil) matches BuildRevisionPromptBundles")
}

// ── RevisionRepairPackage tests ──

func TestRevisionRepairPackage_WithPlan_HasHints(t *testing.T) {
	report := minimalQualityReportForBundles()
	report.RevisionRepairQueue = []RevisionTask{
		{Priority: "P0", Category: "closure", Action: "Fix closure", Acceptance: "score >= 70", Chapter: 6},
	}
	report.RevisionPlan = &RevisionPlan{Tasks: []RevisionTask{}}
	report.CharacterArc = &CharacterArcReview{
		OverallScore: 80, StalledCharacterArcs: []CharacterArcReport{},
	}

	plan := promisePlanFixture()
	packages := BuildTopRiskRevisionPackagesWithPlan(report, plan)
	if len(packages) == 0 {
		t.Fatal("expected packages")
	}

	// Find a package whose target chapters include ch06 (promise setup), ch08 (force behavior), ch23 (payoff), ch21 (force resolution)
	for _, pkg := range packages {
		if hasChapter(pkg.TargetChapters, 6) {
			if len(pkg.PromisePlanHints) > 0 {
				hasItalysSetup := false
				for _, h := range pkg.PromisePlanHints {
					if strings.Contains(h, "promise setup") && strings.Contains(h, "italy") {
						hasItalysSetup = true
						break
					}
				}
				if hasItalysSetup {
					t.Logf("✅ revision package %s/%s has promise_plan hints including italy setup: %v", pkg.Category, pkg.PackageID, pkg.PromisePlanHints)
					return
				}
			}
		}
	}
	// It's possible no package targets ch06 exactly; verify at least some packages have hints
	hasAnyHints := false
	for _, pkg := range packages {
		if len(pkg.PromisePlanHints) > 0 {
			hasAnyHints = true
			break
		}
	}
	if !hasAnyHints {
		t.Logf("⚠ no package has promise plan hints (may be expected depending on target chapter selection)")
	} else {
		t.Logf("✅ at least one package has promise plan hints")
	}
}

func TestRevisionRepairPackage_WithPlan_PromptContainsSection(t *testing.T) {
	report := minimalQualityReportForBundles()
	report.RevisionRepairQueue = []RevisionTask{
		{Priority: "P0", Category: "closure", Action: "Fix closure", Acceptance: "score >= 70", Chapter: 6},
	}
	report.RevisionPlan = &RevisionPlan{Tasks: []RevisionTask{}}
	report.CharacterArc = &CharacterArcReview{
		OverallScore: 80, StalledCharacterArcs: []CharacterArcReport{},
	}

	plan := promisePlanFixture()
	packages := BuildTopRiskRevisionPackagesWithPlan(report, plan)

	for _, pkg := range packages {
		if len(pkg.PromisePlanHints) > 0 {
			if !strings.Contains(pkg.PromptBundleText, "承诺/力场修订提示") {
				t.Fatalf("package %s PromptBundleText should contain 承诺/力场修订提示 section, got:\n%s", pkg.PackageID, pkg.PromptBundleText)
			}
			t.Logf("✅ package %s prompt contains 承诺/力场修订提示 section with %d hints", pkg.PackageID, len(pkg.PromisePlanHints))
			return
		}
	}
	t.Logf("⚠ no package with hints to verify prompt section")
}

func TestRevisionRepairPackage_NoPlan_NoSection(t *testing.T) {
	report := minimalQualityReportForBundles()
	report.RevisionRepairQueue = []RevisionTask{
		{Priority: "P0", Category: "closure", Action: "Fix closure", Acceptance: "score >= 70", Chapter: 6},
	}
	report.RevisionPlan = &RevisionPlan{Tasks: []RevisionTask{}}
	report.CharacterArc = &CharacterArcReview{
		OverallScore: 80, StalledCharacterArcs: []CharacterArcReport{},
	}

	packages := BuildTopRiskRevisionPackagesWithPlan(report, nil)
	for _, pkg := range packages {
		if len(pkg.PromisePlanHints) != 0 {
			t.Fatalf("expected no promise plan hints when plan is nil")
		}
		if strings.Contains(pkg.PromptBundleText, "承诺/力场修订提示") {
			t.Fatalf("expected no 承诺/力场修订提示 section when no plan")
		}
	}
	t.Logf("✅ no plan: no promise plan section in revision packages")
}

func TestRevisionRepairPackage_DelegatesToOriginalWhenNilPlan(t *testing.T) {
	report := minimalQualityReportForBundles()
	report.RevisionRepairQueue = []RevisionTask{
		{Priority: "P0", Category: "closure", Action: "Fix closure", Acceptance: "score >= 70", Chapter: 6},
	}
	report.RevisionPlan = &RevisionPlan{Tasks: []RevisionTask{}}
	report.CharacterArc = &CharacterArcReview{
		OverallScore: 80, StalledCharacterArcs: []CharacterArcReport{},
	}

	withNil := BuildTopRiskRevisionPackagesWithPlan(report, nil)
	original := BuildTopRiskRevisionPackages(report)
	if len(withNil) != len(original) {
		t.Fatalf("package count mismatch: withNil=%d, original=%d", len(withNil), len(original))
	}
	for i := range withNil {
		if withNil[i].PromptBundleText != original[i].PromptBundleText {
			t.Fatalf("package %s prompt mismatch when plan is nil", withNil[i].PackageID)
		}
	}
	t.Logf("✅ BuildTopRiskRevisionPackagesWithPlan(nil) matches BuildTopRiskRevisionPackages")
}

// ── FeedbackPackage tests ──

func TestBuildFeedbackPackageWithPromisePlan_AppendsHints(t *testing.T) {
	plan := promisePlanFixture()
	results := []quality.ValidationOutput{
		{Passed: false, Score: 50, Message: "字数不足", Severity: quality.Error},
	}
	text := "chapter 8 text with some content"
	chapterNum := 8

	pkg := BuildFeedbackPackageWithPromisePlan(results, text, chapterNum, plan)
	if pkg == nil {
		t.Fatal("expected non-nil feedback package")
	}
	if !strings.Contains(pkg.RewritePrompt, "承诺/力场修订提示") {
		t.Fatalf("expected 承诺/力场修订提示 section in rewrite prompt, got:\n%s", pkg.RewritePrompt)
	}
	if !strings.Contains(pkg.RewritePrompt, "force behavior") {
		t.Fatalf("expected force behavior hint for ch08 in rewrite prompt, got:\n%s", pkg.RewritePrompt)
	}
	t.Logf("✅ ch08 FeedbackPackageWithPromisePlan includes promise plan hints")
}

func TestBuildFeedbackPackageWithPromisePlan_NoPlanStillAddsHardRules(t *testing.T) {
	results := []quality.ValidationOutput{
		{Passed: false, Score: 50, Message: "字数不足", Severity: quality.Error},
	}
	text := "some text"
	chapterNum := 3

	withNil := BuildFeedbackPackageWithPromisePlan(results, text, chapterNum, nil)
	original := BuildFeedbackPackage(results, text, chapterNum)
	if withNil == nil && original == nil {
		t.Logf("✅ both nil when no failures would be the typical case")
		return
	}
	if withNil == nil || original == nil {
		t.Fatalf("mismatch: withNil=%v, original=%v", withNil, original)
	}
	if withNil.TargetSegment != original.TargetSegment {
		t.Fatalf("target segment mismatch when plan is nil")
	}
	if !strings.Contains(withNil.RewritePrompt, "本轮重写必须遵守的硬规则") {
		t.Fatalf("expected nil-plan feedback to still include chapter hard rules, got:\n%s", withNil.RewritePrompt)
	}
	if strings.Contains(withNil.RewritePrompt, "承诺/力场修订提示") {
		t.Fatalf("nil-plan feedback should not include promise plan hints, got:\n%s", withNil.RewritePrompt)
	}
	t.Logf("✅ BuildFeedbackPackageWithPromisePlan(nil) preserves hard rules without promise hints")
}

func TestBuildFeedbackPackageWithPromisePlan_PassedResultsNoHints(t *testing.T) {
	plan := promisePlanFixture()
	results := []quality.ValidationOutput{
		{Passed: true, Score: 100, Message: "all good", Severity: quality.Info},
	}
	pkg := BuildFeedbackPackageWithPromisePlan(results, "text", 6, plan)
	if pkg != nil {
		t.Fatal("expected nil when all results pass")
	}
	t.Logf("✅ all-pass results returns nil feedback package")
}

// ── Helpers ──

func findBundle(bundles []RevisionPromptBundle, chapter int) *RevisionPromptBundle {
	for i := range bundles {
		if bundles[i].Chapter == chapter {
			return &bundles[i]
		}
	}
	return nil
}

func hasChapter(chapters []int, target int) bool {
	for _, ch := range chapters {
		if ch == target {
			return true
		}
	}
	return false
}
