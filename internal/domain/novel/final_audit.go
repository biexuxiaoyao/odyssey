package noveldomain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/domain/novel/adapter"
	"github.com/odyssey-ai/odyssey/internal/knowledge"
)

// ── AuditRewritePlan ─────────────────────────────────────────────

// ResidualCategory classifies a residual final-audit issue so that
// the report consumer (and tests) can distinguish real bugs from
// declared-intentional choices and bookkeeping drift.
//
// Semantics:
//   - prose_unresolved   — declared resolved in bookkeeping / closure
//     tracker, but reader-visible prose still does
//     not close it. Real bug, must surface and
//     counts toward pass-blocking issue total.
//   - intentional_choice — open-by-design per plot_threads.yaml /
//     chapter notes / intentionalPlotThreads /
//     intentionalObjects. Surfaced for visibility
//     but does NOT block pass (analogous to
//     BookkeepingOnlyIssues).
//   - bookkeeping_unclosed — bookkeeping drift only: declared resolved
//     AND not reader-visible. Already excluded
//     from blocking issue count via
//     BookkeepingOnlyIssues; this tag makes the
//     provenance machine-readable.
type ResidualCategory string

const (
	ResidualProseUnresolved     ResidualCategory = "prose_unresolved"
	ResidualIntentionalChoice   ResidualCategory = "intentional_choice"
	ResidualBookkeepingUnclosed ResidualCategory = "bookkeeping_unclosed"
	ResidualMechanismFailure    ResidualCategory = "mechanism_failure"
)

// CategorizePlotThread returns the residual category for a plot thread
// title. Defaults to prose_unresolved; returns intentional_choice when
// the title appears in chapters.go's intentionalPlotThreads map.
func CategorizePlotThread(title string) ResidualCategory {
	if _, ok := IsIntentionalPlotThread(title); ok {
		return ResidualIntentionalChoice
	}
	return ResidualProseUnresolved
}

// CategorizeObject returns the residual category for an object name.
// Defaults to prose_unresolved; returns intentional_choice when the
// name appears in chapters.go's intentionalObjects map.
func CategorizeObject(name string) ResidualCategory {
	if _, ok := IsIntentionalObject(name); ok {
		return ResidualIntentionalChoice
	}
	return ResidualProseUnresolved
}

// CategorizeForeshadowing returns the residual category for a
// foreshadowing description. Defaults to prose_unresolved; for now we
// have no intentional-foreshadowing registry, so this is always
// prose_unresolved. Kept as a helper so consumers re-categorize
// uniformly.
func CategorizeForeshadowing(_ string) ResidualCategory {
	return ResidualProseUnresolved
}

// CategorizeResidualIssue returns the residual category for an
// arbitrary residual issue, given a free-form kind/key pair. Used by
// downstream consumers (e.g. report rendering) that want to re-derive
// the category without re-implementing the lookup rules.
//
// kind is one of "plot_thread", "object", "foreshadowing"; key is the
// title/name/description. Unknown kinds fall through to
// prose_unresolved.
func CategorizeResidualIssue(kind, key string) ResidualCategory {
	switch kind {
	case "plot_thread":
		return CategorizePlotThread(key)
	case "object":
		return CategorizeObject(key)
	case "foreshadowing":
		return CategorizeForeshadowing(key)
	case "mechanism_failure":
		return ResidualMechanismFailure
	default:
		return ResidualProseUnresolved
	}
}

// AuditRewritePlan identifies chapters that must be rewritten after a
// final audit finds issues. It is stored as an artifact so that re-driven
// tasks can skip clean chapters and regenerate only flagged ones.
type AuditRewritePlan struct {
	ChaptersToRewrite []ChapterRewriteItem `json:"chapters_to_rewrite"`
	Summary           string               `json:"summary"`
}

// ChapterRewriteItem describes a single chapter that failed audit and
// provides the rewrite feedback to inject into the regeneration prompt.
type ChapterRewriteItem struct {
	ChapterNum      int      `json:"chapter_num"`
	IssuesFound     []string `json:"issues_found"`
	RewriteFeedback string   `json:"rewrite_feedback"`
}

// buildAuditRewritePlan generates an AuditRewritePlan from a FinalAuditReport.
// Returns nil if no issues were found (all chapters passed).
func (p *Plugin) buildAuditRewritePlan(report *FinalAuditReport) *AuditRewritePlan {
	// Collect chapter-level issues from each report section.
	// chapterIssues maps chapter number → list of issue descriptions.
	chapterIssues := make(map[int][]string)

	for _, gap := range report.UnresolvedForeshadowing {
		ch := gap.PayoffChapter
		if ch <= 0 {
			ch = gap.PlantedChapter
		}
		if ch > 0 {
			chapterIssues[ch] = append(chapterIssues[ch],
				fmt.Sprintf("unresolved foreshadowing: %s (status=%s)", gap.Description, gap.Status))
		}
	}
	for _, gap := range report.UnresolvedThreads {
		ch := gap.ResolvedChapter
		if ch <= 0 {
			ch = gap.IntroducedChapter
		}
		if ch > 0 {
			chapterIssues[ch] = append(chapterIssues[ch],
				fmt.Sprintf("unresolved plot thread: %s (status=%s)", gap.Title, gap.Status))
		}
	}
	for _, gap := range report.CognitiveClosureGaps {
		if gap.ExpectedClosureChapter > 0 {
			chapterIssues[gap.ExpectedClosureChapter] = append(chapterIssues[gap.ExpectedClosureChapter],
				fmt.Sprintf("cognitive closure gap: %s (%s ↔ %s)", gap.Description, gap.CharacterA, gap.CharacterB))
		}
	}
	for _, leak := range report.NeverRevealFactLeaks {
		if leak.FoundInChapter > 0 {
			chapterIssues[leak.FoundInChapter] = append(chapterIssues[leak.FoundInChapter],
				fmt.Sprintf("never-reveal fact leak: %s — %s", leak.FactDescription, leak.Evidence))
		}
	}
	for _, f := range report.NovelClosureFindings {
		if !novelClosureFindingBlocks(f) {
			continue
		}
		ch := f.Chapter
		if ch <= 0 {
			ch = p.finalAuditFallbackChapter()
		}
		if ch > 0 {
			chapterIssues[ch] = append(chapterIssues[ch],
				fmt.Sprintf("novel closure finding [%s]: %s", f.Severity, f.Description))
		}
	}
	for _, gap := range report.KeyDetailCoverageGaps {
		if gap.Chapter > 0 {
			chapterIssues[gap.Chapter] = append(chapterIssues[gap.Chapter],
				fmt.Sprintf("KeyDetails coverage %.0f%% below 60%% (%d/%d covered)",
					gap.Coverage*100, gap.Covered, gap.Total))
		}
	}

	// P3: SelfHealSuggestions → chapter-level rewrite feedback
	for _, s := range report.SelfHealSuggestions {
		ch := p.finalAuditFallbackChapter()
		chapterIssues[ch] = append(chapterIssues[ch],
			fmt.Sprintf("self-heal [%s/%s]: %s", s.Category, s.Priority, s.Suggestion))
	}

	// P3: InterventionProposals → rewrite suggestions
	for _, ip := range report.InterventionProposals {
		ch := p.finalAuditFallbackChapter()
		chapterIssues[ch] = append(chapterIssues[ch],
			fmt.Sprintf("intervention [%s/%s] for %s: %s", ip.Type, ip.Priority, ip.TargetChar, ip.Description))
	}

	// P3: GranularityFindings → missing event warnings
	for _, gf := range report.GranularityFindings {
		ch := gf.Chapter
		if ch <= 0 {
			ch = p.finalAuditFallbackChapter()
		}
		chapterIssues[ch] = append(chapterIssues[ch],
			fmt.Sprintf("granularity [%s]: %s", gf.Type, gf.Detail))
	}

	if len(chapterIssues) == 0 {
		return nil
	}

	var plan AuditRewritePlan
	for chNum, issues := range chapterIssues {
		rewriteFeedback := buildChapterRewriteFeedback(chNum, issues)
		plan.ChaptersToRewrite = append(plan.ChaptersToRewrite, ChapterRewriteItem{
			ChapterNum:      chNum,
			IssuesFound:     issues,
			RewriteFeedback: rewriteFeedback,
		})
	}

	// Sort by chapter number for deterministic replay
	sort.Slice(plan.ChaptersToRewrite, func(i, j int) bool {
		return plan.ChaptersToRewrite[i].ChapterNum < plan.ChaptersToRewrite[j].ChapterNum
	})

	plan.Summary = fmt.Sprintf("%d chapters flagged for rewrite with %d total issues",
		len(plan.ChaptersToRewrite), len(chapterIssues))
	return &plan
}

// buildChapterRewriteFeedback creates a single rewrite instruction for one chapter
// based on all issues found in that chapter.
func buildChapterRewriteFeedback(chapterNum int, issues []string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Chapter %d rewrite required. Issues found:\n", chapterNum))
	for _, issue := range issues {
		b.WriteString(fmt.Sprintf("  - %s\n", issue))
	}
	b.WriteString("\nRewrite instructions:\n")
	b.WriteString("- Ensure all KeyDetails are covered\n")
	b.WriteString("- Check epistemic boundaries: POV characters must only know what they have channels to know\n")
	b.WriteString("- Verify never-reveal facts are not leaked into text\n")
	b.WriteString("- Confirm plot threads and foreshadowing reach resolution\n")
	b.WriteString("- Align with StoryContract world rules\n")
	return b.String()
}

// ── P3: World Engine full audit structs ─────────────────────────

// InterventionProposal describes a recommended narrative intervention
// identified by the full world audit.
type InterventionProposal struct {
	Type        string `json:"type"` // foreshadow/escalate/plant_theme/cool_down
	TargetChar  string `json:"target_character"`
	Priority    string `json:"priority"` // critical/high/medium/low
	Description string `json:"description"`
}

// GranularityFinding describes a missing-event or insufficient-cause
// finding from the granularity audit pass.
type GranularityFinding struct {
	Type    string `json:"type"` // missing_event/missing_trace/insufficient_cause
	Chapter int    `json:"chapter"`
	Detail  string `json:"detail"`
}

// AuditSuggestion is a self-heal recommendation from the full audit.
type AuditSuggestion struct {
	Category   string `json:"category"` // health/intervention/granularity
	Priority   string `json:"priority"`
	Suggestion string `json:"suggestion"` // "message" from Python AuditSuggestion
}

// convertAuditSuggestionsToFindings maps AuditSuggestion entries to
// GranularityFinding entries for backward compatibility with the rewrite
// plan builder.
func (p *Plugin) convertAuditSuggestionsToFindings(suggestions []AuditSuggestion) []GranularityFinding {
	var findings []GranularityFinding
	for _, s := range suggestions {
		findings = append(findings, GranularityFinding{
			Type:    s.Category,
			Chapter: p.finalAuditFallbackChapter(),
			Detail:  fmt.Sprintf("[%s] %s", s.Priority, s.Suggestion),
		})
	}
	return findings
}

// ── FinalAuditReport ────────────────────────────────────────────

// FinalAuditReport is the result of a full-book consistency audit run
// after all chapters are complete (completedHook).
type FinalAuditReport struct {
	UnresolvedForeshadowing []ForeshadowingGap `json:"unresolved_foreshadowing"`
	UnresolvedThreads       []PlotThreadGap    `json:"unresolved_threads"`
	DriftedGoals            []GoalDrift        `json:"drifted_goals"`
	MetaBeliefDrift         []MetaBeliefGap    `json:"meta_belief_drift,omitempty"`
	DramaticIronyGaps       []DramaticIronyGap `json:"dramatic_irony_gaps,omitempty"`
	OrphanedObjects         []ObjectGap        `json:"orphaned_objects"`

	// World Engine audit results (only populated when WE is available)
	CognitiveClosureGaps []CognitiveClosureGap `json:"cognitive_closure_gaps,omitempty"`
	NeverRevealFactLeaks []NeverRevealFactLeak `json:"never_reveal_fact_leaks,omitempty"`

	// Novel closure check findings
	NovelClosureFindings []adapter.ClosureFinding `json:"novel_closure_findings,omitempty"`

	// Generated chapter coverage findings
	KeyDetailCoverageGaps []KeyDetailCoverageGap `json:"key_detail_coverage_gaps,omitempty"`

	// P3: World Engine full health audit (raw JSON to avoid schema drift)
	WorldEngineHealthReport json.RawMessage        `json:"world_engine_health_report,omitempty"`
	InterventionProposals   []InterventionProposal `json:"intervention_proposals,omitempty"`
	GranularityFindings     []GranularityFinding   `json:"granularity_findings,omitempty"`
	SelfHealSuggestions     []AuditSuggestion      `json:"self_heal_suggestions,omitempty"`
	Quality                 *NovelQualitySummary   `json:"quality,omitempty"`

	// Prose-visible closure (v0.5.1-P1-2)
	// VisibilityGaps: 声明已闭合但正文不可见的项（declared resolved ≠ reader-visible resolved）
	VisibilityGaps        []string `json:"visibility_gaps,omitempty"`
	BookkeepingOnlyIssues int      `json:"bookkeeping_only_issues"`

	// ResidualCategoryCounts surfaces the three-way breakdown of residual
	// final-audit findings so downstream tooling (CLI, dashboards) can
	// distinguish reader-visible prose gaps from informational/intentional
	// choices and from bookkeeping-only drift. Keys are the string forms of
	// ResidualCategory constants ("prose_unresolved", "intentional_choice",
	// "bookkeeping_unclosed"). Populated during recalculateStatus().
	ResidualCategoryCounts map[string]int `json:"residual_category_counts,omitempty"`

	Passed  bool   `json:"passed"`
	Summary string `json:"summary"`
}

// ── Residual category taxonomy (v0.5.3) ─────────────────────────
//
// ResidualCategory / constants / CategoryCounts() are owned by SubAgent A
// and live earlier in this file (see top of file). This section is the
// historical merge marker — kept empty intentionally so downstream
// diff-trackers stay aligned. Real definitions:
//   - type ResidualCategory: near top of file
//   - func (r *FinalAuditReport) CategoryCounts: in the reporting section
//     (reads the per-gap Category fields).

type KeyDetailCoverageGap struct {
	Chapter  int      `json:"chapter"`
	Title    string   `json:"title"`
	Covered  int      `json:"covered"`
	Total    int      `json:"total"`
	Coverage float64  `json:"coverage"`
	Missing  []string `json:"missing"`
}

// CognitiveClosureGap represents an unclosed cognitive gap between characters.
type CognitiveClosureGap struct {
	GapID                  string `json:"gap_id"`
	Description            string `json:"description"`
	CharacterA             string `json:"character_a"`
	CharacterB             string `json:"character_b"`
	ExpectedClosureChapter int    `json:"expected_closure_chapter"`
}

// NeverRevealFactLeak represents a never-reveal fact that leaked into chapter text.
type NeverRevealFactLeak struct {
	FactDescription string `json:"fact_description"`
	FoundInChapter  int    `json:"found_in_chapter"`
	Evidence        string `json:"evidence"`
}

type ForeshadowingGap struct {
	Description    string           `json:"description"`
	PlantedChapter int              `json:"planted_chapter"`
	PayoffChapter  int              `json:"payoff_chapter"`
	Status         string           `json:"status"`
	Category       ResidualCategory `json:"category,omitempty"`
}

type PlotThreadGap struct {
	Title             string           `json:"title"`
	IntroducedChapter int              `json:"introduced_chapter"`
	ResolvedChapter   int              `json:"resolved_chapter"`
	Status            string           `json:"status"`
	Category          ResidualCategory `json:"category,omitempty"`
}

type GoalDrift struct {
	Title       string  `json:"title"`
	MinScent    float64 `json:"min_scent"`
	MaxScent    float64 `json:"max_scent"`
	DriftStatus string  `json:"drift_status"`
	Detail      string  `json:"detail"`
}

type ObjectGap struct {
	Name            string           `json:"name"`
	TrajectoryType  string           `json:"trajectory_type"`
	Status          string           `json:"status"`
	LastSeenChapter int              `json:"last_seen_chapter"`
	Note            string           `json:"note"`
	Category        ResidualCategory `json:"category,omitempty"`
}

type MetaBeliefGap struct {
	BelieverID       string           `json:"believer_id"`
	TargetID         string           `json:"target_id"`
	SubjectID        string           `json:"subject_id"`
	ExpectedAccuracy float64          `json:"expected_accuracy"`
	CurrentAccuracy  float64          `json:"current_accuracy"`
	DriftDescription string           `json:"drift_description"`
	Category         ResidualCategory `json:"category,omitempty"`
}

type DramaticIronyGap struct {
	Description string `json:"description"`
	Character   string `json:"character"`
	Secret      string `json:"secret"`
	Chapter     int    `json:"chapter"`
}

// evaluateMetaBeliefDrift checks seeded meta-beliefs against current chapter state.
func (p *Plugin) evaluateMetaBeliefDrift() []MetaBeliefGap {
	pairs := DefaultCharacterPairs()
	if len(pairs) == 0 {
		return nil
	}
	var gaps []MetaBeliefGap
	for _, pair := range pairs {
		for _, mb := range pair.MetaBeliefs {
			if mb.Accuracy < 0.5 {
				gaps = append(gaps, MetaBeliefGap{
					BelieverID:       mb.BelieverID,
					TargetID:         mb.TargetID,
					SubjectID:        mb.SubjectID,
					ExpectedAccuracy: mb.Accuracy,
					CurrentAccuracy:  mb.Accuracy,
					DriftDescription: fmt.Sprintf("%s对%s关于%s的判断存在偏差（准确度%.0f%%）",
						mb.BelieverID, mb.TargetID, mb.SubjectID, mb.Accuracy*100),
					Category: ResidualProseUnresolved,
				})
			}
		}
	}
	return gaps
}

// evaluateDramaticIrony collects facts known to the reader but hidden from characters.
func (p *Plugin) evaluateDramaticIrony() []DramaticIronyGap {
	return nil // simplified: expanded by World Engine integration
}

// JSON returns the report marshalled as indented JSON.
func (r *FinalAuditReport) JSON() []byte {
	data, _ := json.MarshalIndent(r, "", "  ")
	return data
}

// ── runFinalAudit ───────────────────────────────────────────────

// runFinalAudit scans AllChapters for:
//  1. Unresolved foreshadowing (payoff_chapter ≤ 25, status != resolved)
//  2. Unresolved plot threads (resolved_chapter ≤ 25, status != resolved)
//  3. Orphaned objects (trajectory_type = "伏笔回收", status != resolved)
//  4. Narrative goal drift (scentLevel min across target window)
//  5. World Engine cognitive closure gaps (WE available only)
//  6. World Engine never-reveal fact leaks (WE available only)
//
// Returns the audit report and knowledge writes to update
// NarrativeGoal.DriftStatus.
func (p *Plugin) runFinalAudit() (*FinalAuditReport, []knowledge.Write) {
	report := &FinalAuditReport{Passed: true}
	var knowledgeWrites []knowledge.Write

	// ── 1. Foreshadowing: payoff ≤ 25 but status != resolved ──
	foreshadowingGaps := collectForeshadowingGaps()
	report.UnresolvedForeshadowing = foreshadowingGaps

	// ── 2. Plot threads: resolved_chapter ≤ 25 but status != resolved ──
	threadGaps := p.collectPlotThreadGaps()
	report.UnresolvedThreads = threadGaps

	// ── 3. Orphaned objects: trajectory_type = "伏笔回收" 且未闭合 ──
	objectGaps := collectObjectGaps()
	report.OrphanedObjects = objectGaps

	// ── 4. Narrative goal drift re-evaluation ──
	goals := NarrativeGoals()
	for _, goal := range goals {
		gd, kw := evaluateGoalDrift(goal)
		report.DriftedGoals = append(report.DriftedGoals, gd)
		if kw.EntityType != "" {
			knowledgeWrites = append(knowledgeWrites, kw)
		}
	}

	// ── 5+6. World Engine 认知闭环 + 永不揭示事实泄漏检查 ──
	if p.worldEngineDB != "" && p.worldEngineProject != "" {
		cognitiveGaps, neverRevealLeaks := p.runWEFinalAudit(context.Background())
		report.CognitiveClosureGaps = cognitiveGaps
		report.NeverRevealFactLeaks = neverRevealLeaks
	}

	// ── 7. Generated text vs KeyDetails coverage ──
	report.KeyDetailCoverageGaps = p.collectKeyDetailCoverageGaps()

	// ── 8. Meta-belief drift evaluation ──
	report.MetaBeliefDrift = p.evaluateMetaBeliefDrift()

	// ── 9. Dramatic irony evaluation ──
	report.DramaticIronyGaps = p.evaluateDramaticIrony()

	// ── 10. Prose-visible closure check (v0.5.1-P1-2) ──
	// 检查声明已闭合（status="resolved"）但正文中无可见证据的项
	report.VisibilityGaps, report.BookkeepingOnlyIssues = p.collectProseVisibilityGaps(report)

	report.recalculateStatus()

	return report, knowledgeWrites
}

func (r *FinalAuditReport) recalculateStatus() {
	rawIssueCount := len(r.UnresolvedForeshadowing) + len(r.UnresolvedThreads) + len(r.OrphanedObjects) +
		len(r.CognitiveClosureGaps) + len(r.NeverRevealFactLeaks) +
		len(r.MetaBeliefDrift) + len(r.DramaticIronyGaps) +
		countBlockingNovelClosureFindings(r.NovelClosureFindings)
	// KeyDetailCoverageGaps are excluded from rawIssueCount: they reflect
	// writing-guidance coverage (e.g. "use ambient sound instead of dialogue"),
	// not reader-visible prose closure. They remain in the report for manual review.
	// intentional_choice items are surfaced for visibility but do NOT
	// block pass (analogous to BookkeepingOnlyIssues today).
	intentional := r.countIntentionalGapEntries()
	issueCount := rawIssueCount - intentional
	if issueCount < 0 {
		issueCount = 0
	}
	// BookkeepingOnlyIssues are visibility-gap warnings, not blocking for pass/fail
	driftedCount := 0
	for _, gd := range r.DriftedGoals {
		if gd.DriftStatus != "on_track" {
			driftedCount++
		}
	}
	r.Passed = issueCount == 0
	r.Summary = fmt.Sprintf("Audit complete: %d unresolved items (%d intentional excluded), %d drifted goals, %d visibility gaps (%d bookkeeping-only)",
		issueCount, intentional, driftedCount, len(r.VisibilityGaps), r.BookkeepingOnlyIssues)

	// Populate ResidualCategoryCounts from CategoryCounts() so the JSON
	// report and CLI breakdown share a single source of truth. Also append
	// a human-readable breakdown line to Summary (keeps the existing first
	// line intact for legacy parsers that split on the first newline).
	cc := r.CategoryCounts()
	r.ResidualCategoryCounts = map[string]int{
		string(ResidualProseUnresolved):     cc[ResidualProseUnresolved],
		string(ResidualIntentionalChoice):   cc[ResidualIntentionalChoice],
		string(ResidualBookkeepingUnclosed): cc[ResidualBookkeepingUnclosed],
		string(ResidualMechanismFailure):    cc[ResidualMechanismFailure],
	}
		r.Summary = fmt.Sprintf("%s\nresidual breakdown: prose_unresolved=%d, intentional_choice=%d, bookkeeping_unclosed=%d, mechanism_failure=%d",
		r.Summary,
		cc[ResidualProseUnresolved],
		cc[ResidualIntentionalChoice],
		cc[ResidualBookkeepingUnclosed],
		cc[ResidualMechanismFailure])
}

// countIntentionalGapEntries totals all gap-struct entries tagged as
// ResidualIntentionalChoice across the report.
func (r *FinalAuditReport) countIntentionalGapEntries() int {
	count := 0
	for _, g := range r.UnresolvedForeshadowing {
		if g.Category == ResidualIntentionalChoice {
			count++
		}
	}
	for _, g := range r.UnresolvedThreads {
		if g.Category == ResidualIntentionalChoice {
			count++
		}
	}
	for _, g := range r.OrphanedObjects {
		if g.Category == ResidualIntentionalChoice {
			count++
		}
	}
	for _, g := range r.MetaBeliefDrift {
		if g.Category == ResidualIntentionalChoice {
			count++
		}
	}
	return count
}

// CategoryCounts returns per-category totals across all gap slices
// that carry a ResidualCategory tag (ForeshadowingGap, PlotThreadGap,
// ObjectGap, MetaBeliefGap). The bookkeeping_unclosed bucket also
// includes the legacy BookkeepingOnlyIssues counter so consumers see a
// single per-category view.
//
// The returned map always contains all three category keys (zero when
// no entries fall into that bucket) so callers can index without nil
// checks.
func (r *FinalAuditReport) CategoryCounts() map[ResidualCategory]int {
	counts := map[ResidualCategory]int{
		ResidualProseUnresolved:     0,
		ResidualIntentionalChoice:   0,
		ResidualBookkeepingUnclosed: 0,
		ResidualMechanismFailure:    0,
	}
	tally := func(c ResidualCategory) {
		if c == "" {
			c = ResidualProseUnresolved
		}
		counts[c]++
	}
	for _, g := range r.UnresolvedForeshadowing {
		tally(g.Category)
	}
	for _, g := range r.UnresolvedThreads {
		tally(g.Category)
	}
	for _, g := range r.OrphanedObjects {
		tally(g.Category)
	}
	for _, g := range r.MetaBeliefDrift {
		tally(g.Category)
	}
	// Legacy bookkeeping-only counter folds into bookkeeping_unclosed.
	counts[ResidualBookkeepingUnclosed] += r.BookkeepingOnlyIssues
	return counts
}

func (p *Plugin) collectKeyDetailCoverageGaps() []KeyDetailCoverageGap {
	if len(p.chapters) == 0 {
		return nil
	}
	defs := p.chaptersDef
	if len(defs) == 0 {
		defs = AllChapters
	}

	var gaps []KeyDetailCoverageGap
	for i, text := range p.chapters {
		if i >= len(defs) || strings.TrimSpace(text) == "" {
			continue
		}
		ch := defs[i]
		if len(ch.KeyDetails) == 0 {
			continue
		}
		covered := countCoveredDetails(text, ch.KeyDetails)
		coverage := float64(covered) / float64(len(ch.KeyDetails))
		if coverage >= 0.6 {
			continue
		}
		gaps = append(gaps, KeyDetailCoverageGap{
			Chapter:  ch.Number,
			Title:    ch.Title,
			Covered:  covered,
			Total:    len(ch.KeyDetails),
			Coverage: coverage,
			Missing:  missingKeyDetails(text, ch.KeyDetails),
		})
	}
	return gaps
}

func countBlockingNovelClosureFindings(findings []adapter.ClosureFinding) int {
	count := 0
	for _, finding := range findings {
		if novelClosureFindingBlocks(finding) {
			count++
		}
	}
	return count
}

// countReportIssues returns the total number of issues in a FinalAuditReport
// (excluding drifted goals, which are tracked separately via DriftedGoals,
// and excluding intentional_choice items, which are surfaced for visibility
// but do not block pass — analogous to BookkeepingOnlyIssues).
func countReportIssues(report *FinalAuditReport) int {
	raw := len(report.UnresolvedForeshadowing) + len(report.UnresolvedThreads) + len(report.OrphanedObjects) +
		len(report.CognitiveClosureGaps) + len(report.NeverRevealFactLeaks) + len(report.KeyDetailCoverageGaps) +
		len(report.MetaBeliefDrift) + len(report.DramaticIronyGaps) +
		countBlockingNovelClosureFindings(report.NovelClosureFindings)
	intentional := report.countIntentionalGapEntries()
	if raw-intentional < 0 {
		return 0
	}
	return raw - intentional
}

// logRemainingAuditIssues prints each unresolved issue from a FinalAuditReport
// after max re-drive rounds have been exhausted.
func logRemainingAuditIssues(report *FinalAuditReport) {
	for _, gap := range report.UnresolvedForeshadowing {
		fmt.Printf("    · foreshadowing: %s (ch%d → ch%d, status=%s)\n",
			gap.Description, gap.PlantedChapter, gap.PayoffChapter, gap.Status)
	}
	for _, gap := range report.UnresolvedThreads {
		fmt.Printf("    · plot thread: %s (ch%d → ch%d, status=%s)\n",
			gap.Title, gap.IntroducedChapter, gap.ResolvedChapter, gap.Status)
	}
	for _, gap := range report.CognitiveClosureGaps {
		fmt.Printf("    · cognitive gap: %s (%s ↔ %s, expected ch%d)\n",
			gap.Description, gap.CharacterA, gap.CharacterB, gap.ExpectedClosureChapter)
	}
	for _, leak := range report.NeverRevealFactLeaks {
		fmt.Printf("    · fact leak: %s (ch%d)\n", leak.FactDescription, leak.FoundInChapter)
	}
	for _, gap := range report.KeyDetailCoverageGaps {
		fmt.Printf("    · KeyDetails: ch%02d %q coverage=%.0f%% (%d/%d)\n",
			gap.Chapter, gap.Title, gap.Coverage*100, gap.Covered, gap.Total)
	}
	for _, gd := range report.DriftedGoals {
		if gd.DriftStatus != "on_track" {
			fmt.Printf("    · goal drift: %s status=%s (%s)\n", gd.Title, gd.DriftStatus, gd.Detail)
		}
	}
	for _, f := range report.NovelClosureFindings {
		if novelClosureFindingBlocks(f) {
			fmt.Printf("    · novel closure [%s]: %s (ch%d)\n", f.Severity, f.Description, f.Chapter)
		}
	}
}

func novelClosureFindingBlocks(finding adapter.ClosureFinding) bool {
	severity := strings.ToLower(strings.TrimSpace(finding.Severity))
	switch severity {
	case "error", "warn", "warning":
		return strings.TrimSpace(finding.Description) != ""
	default:
		return false
	}
}

func (p *Plugin) finalAuditFallbackChapter() int {
	if p.chapterCount > 0 {
		return p.chapterCount
	}
	if len(p.chaptersDef) > 0 {
		return len(p.chaptersDef)
	}
	if len(p.chapters) > 0 {
		return len(p.chapters)
	}
	return len(AllChapters)
}

func missingKeyDetails(text string, details []string) []string {
	var missing []string
	for _, detail := range details {
		if !keyDetailPresent(text, detail) {
			missing = append(missing, detail)
		}
	}
	return missing
}

// ── Gap collectors ──────────────────────────────────────────────

func collectForeshadowingGaps() []ForeshadowingGap {
	// Collect latest status per foreshadowing item across all chapters.
	type entry struct {
		planted int
		payoff  int
		status  string
		lastCh  int
	}
	fsMap := make(map[string]*entry)
	for _, ch := range AllChapters {
		for _, fs := range ch.Foreshadowing {
			e, ok := fsMap[fs.Description]
			if !ok {
				e = &entry{planted: fs.PlantedChapter, payoff: fs.PayoffChapter}
				fsMap[fs.Description] = e
			}
			if ch.Number > e.lastCh {
				e.status = fs.Status
				e.lastCh = ch.Number
			}
		}
	}

	var gaps []ForeshadowingGap
	for desc, e := range fsMap {
		if e.payoff > 0 && e.payoff <= 25 && e.status != "resolved" {
			gaps = append(gaps, ForeshadowingGap{
				Description:    desc,
				PlantedChapter: e.planted,
				PayoffChapter:  e.payoff,
				Status:         e.status,
				Category:       CategorizeForeshadowing(desc),
			})
		}
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i].PayoffChapter < gaps[j].PayoffChapter })
	return gaps
}

func (p *Plugin) collectPlotThreadGaps() []PlotThreadGap {
	threadResolved := p.loadPlotThreadConfig()

	type entry struct {
		introduced int
		status     string
		lastCh     int
	}
	ptMap := make(map[string]*entry)
	for _, ch := range AllChapters {
		for _, pt := range ch.PlotThreads {
			e, ok := ptMap[pt.Title]
			if !ok {
				e = &entry{introduced: ch.Number}
				ptMap[pt.Title] = e
			}
			if ch.Number > e.lastCh {
				e.status = pt.Status
				e.lastCh = ch.Number
			}
		}
	}

	var gaps []PlotThreadGap
	for title, resolvedCh := range threadResolved {
		e, ok := ptMap[title]
		if !ok {
			continue
		}
		if resolvedCh <= 25 && e.status != "resolved" {
			gaps = append(gaps, PlotThreadGap{
				Title:             title,
				IntroducedChapter: e.introduced,
				ResolvedChapter:   resolvedCh,
				Status:            e.status,
				Category:          CategorizePlotThread(title),
			})
		}
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i].ResolvedChapter < gaps[j].ResolvedChapter })
	return gaps
}

// ── Shared plot thread config (YAML) ─────────────────────────────

// plotThreadYAMLEntry represents one entry in plot_threads.yaml.
type plotThreadYAMLEntry struct {
	GoID              string
	ResolutionChapter int
}

// loadPlotThreadConfig reads plot_threads.yaml if available, falling back
// to the hardcoded map for backward compatibility.
func (p *Plugin) loadPlotThreadConfig() map[string]int {
	if p.worldEngineProject != "" {
		yamlPath := p.worldEngineProject + "/fixtures/zhongyaowei/plot_threads.yaml"
		if threads, err := loadPlotThreadsYAML(yamlPath); err == nil {
			return threads
		}
	}

	// Fallback: hardcoded map matching the knowledge seeder definitions.
	return map[string]int{
		"药味联结":   22,
		"江辞的退缩":  9,
		"宋晚的不追问": 20,
		"苏念北的契约": 24,
		"车站错过":   24,
		"婚礼的雨":   24,
		"药盒误信":   24,
		"米兰味道":   22,
	}
}

// loadPlotThreadsYAML reads and parses plot_threads.yaml, returning a
// map of go_id → resolution_chapter. Only entries with a non-empty go_id
// are included.
func loadPlotThreadsYAML(path string) (map[string]int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	entries, err := parsePlotThreadsYAML(data)
	if err != nil {
		return nil, err
	}

	result := make(map[string]int, len(entries))
	for _, e := range entries {
		if e.GoID != "" && e.ResolutionChapter > 0 {
			result[e.GoID] = e.ResolutionChapter
		}
	}
	return result, nil
}

// parsePlotThreadsYAML is a minimal YAML subset parser for the
// plot_threads.yaml structure. The project has zero external dependencies
// so we avoid gopkg.in/yaml.v3.
func parsePlotThreadsYAML(data []byte) ([]plotThreadYAMLEntry, error) {
	lines := strings.Split(string(data), "\n")
	var entries []plotThreadYAMLEntry
	var cur *plotThreadYAMLEntry

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		// New list entry starts with "- "
		if strings.HasPrefix(trimmed, "- ") {
			if cur != nil {
				entries = append(entries, *cur)
			}
			cur = &plotThreadYAMLEntry{}
			setPlotThreadField(cur, strings.TrimPrefix(trimmed, "- "))
			continue
		}

		if cur != nil {
			setPlotThreadField(cur, trimmed)
		}
	}

	if cur != nil {
		entries = append(entries, *cur)
	}
	return entries, nil
}

func setPlotThreadField(e *plotThreadYAMLEntry, kv string) {
	colon := strings.Index(kv, ":")
	if colon < 0 {
		return
	}
	key := strings.TrimSpace(kv[:colon])
	val := strings.TrimSpace(kv[colon+1:])
	val = strings.Trim(val, "\"'")

	switch key {
	case "go_id":
		if val != "null" {
			e.GoID = val
		}
	case "resolution_chapter":
		if val != "null" {
			e.ResolutionChapter, _ = strconv.Atoi(val)
		}
	}
}

func collectObjectGaps() []ObjectGap {
	// Trajectory classification comes from the knowledge seeder.
	objTrajectory := make(map[string]string)
	objSeederStatus := make(map[string]string)
	for _, w := range seedObjects() {
		var o Object
		if err := json.Unmarshal(w.Payload, &o); err != nil {
			continue
		}
		objTrajectory[o.Name] = o.TrajectoryType
		objSeederStatus[o.Name] = o.Status
	}

	// Track last-seen chapter per object.
	objLastSeen := make(map[string]int)
	for _, ch := range AllChapters {
		for _, obj := range ch.Objects {
			if ch.Number > objLastSeen[obj.Name] {
				objLastSeen[obj.Name] = ch.Number
			}
		}
	}

	var gaps []ObjectGap
	for name, trajectory := range objTrajectory {
		if trajectory != "伏笔回收" {
			continue
		}
		status := objSeederStatus[name]
		if status != "resolved" {
			gaps = append(gaps, ObjectGap{
				Name:            name,
				TrajectoryType:  trajectory,
				Status:          status,
				LastSeenChapter: objLastSeen[name],
				Note:            fmt.Sprintf("expected resolved, actual %s", status),
				Category:        CategorizeObject(name),
			})
		}
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i].Name < gaps[j].Name })
	return gaps
}

// ── Prose visibility gap collection (v0.5.1-P1-2) ─────────────────

// collectProseVisibilityGaps checks which resolved-in-bookkeeping items lack
// visible evidence in the corresponding chapter prose text. Returns the list
// of visibility gap descriptions and the count of bookkeeping-only issues.
//
// v0.5.3 alignment: this collector consults the canonical closure accessors
// (IsForeshadowingDeclaredResolved / IsPlotThreadDeclaredResolved) so it
// agrees with the rest of the audit on what "declared resolved" means.
// Previously it re-derived per-chapter status by re-iterating raw chapter
// defs, which produced duplicate gap entries when an item was declared
// "resolved" in multiple chapters and disagreed with the bookkeeping
// collectors on which status was "latest".
func (p *Plugin) collectProseVisibilityGaps(report *FinalAuditReport) ([]string, int) {
	var gaps []string
	bookkeepingOnly := 0

	chapters := p.closureChapters()

	// Build a unique map of items keyed by description / title. For each
	// unique item we record the latest chapter where its declared status
	// flipped to "resolved" so the gap message stays chapter-attributable.
	// Then we consult the canonical "declared resolved" accessor as the gate.
	type fsItem struct {
		payoff     int
		declaredCh int
	}
	fsItems := make(map[string]*fsItem)
	for _, ch := range chapters {
		for _, fs := range ch.Foreshadowing {
			if fs.PayoffChapter <= 0 || fs.PayoffChapter > 25 {
				continue
			}
			it, ok := fsItems[fs.Description]
			if !ok {
				it = &fsItem{payoff: fs.PayoffChapter}
				fsItems[fs.Description] = it
			}
			if fs.Status == "resolved" && ch.Number > it.declaredCh {
				it.declaredCh = ch.Number
			}
		}
	}

	fsDescs := make([]string, 0, len(fsItems))
	for d := range fsItems {
		fsDescs = append(fsDescs, d)
	}
	sort.Strings(fsDescs)

	for _, desc := range fsDescs {
		it := fsItems[desc]
		if !p.IsForeshadowingDeclaredResolved(desc) {
			continue
		}
		if isForeshadowingResolvedInProse(desc, it.payoff, p.chapters) {
			continue
		}
		atCh := it.declaredCh
		if atCh == 0 {
			atCh = it.payoff
		}
		gaps = append(gaps, fmt.Sprintf("foreshadowing %q declared resolved in ch%d def but not visible in ch%d prose",
			desc, atCh, it.payoff))
		bookkeepingOnly++
	}

	type ptItem struct{ declaredCh int }
	ptItems := make(map[string]*ptItem)
	for _, ch := range chapters {
		for _, pt := range ch.PlotThreads {
			it, ok := ptItems[pt.Title]
			if !ok {
				it = &ptItem{}
				ptItems[pt.Title] = it
			}
			if pt.Status == "resolved" && ch.Number > it.declaredCh {
				it.declaredCh = ch.Number
			}
		}
	}

	ptTitles := make([]string, 0, len(ptItems))
	for t := range ptItems {
		ptTitles = append(ptTitles, t)
	}
	sort.Strings(ptTitles)

	for _, title := range ptTitles {
		it := ptItems[title]
		if !p.IsPlotThreadDeclaredResolved(title) {
			continue
		}
		if it.declaredCh == 0 {
			continue
		}
		if isPlotThreadResolvedInProse(title, it.declaredCh, p.chapters) {
			continue
		}
		gaps = append(gaps, fmt.Sprintf("plot thread %q declared resolved in ch%d def but not visible in prose",
			title, it.declaredCh))
		bookkeepingOnly++
	}

	return gaps, bookkeepingOnly
}

// VisibilityGapBreakdown returns a coarse breakdown of how the report's
// closure surface is partitioned between (a) items that are declared
// resolved AND visible in prose, (b) declared resolved but with a prose
// gap (the visibility-gap warnings), and (c) items not declared resolved
// at all (the genuine unresolved-foreshadowing / unresolved-thread lists).
//
// Lets surface UI / report tooling render a clean "declared vs visible"
// pie without re-deriving it from VisibilityGaps +
// UnresolvedForeshadowing + UnresolvedThreads.
//
// Counts cover foreshadowing + plot threads only (the two surfaces the
// visibility check covers today).
func (r *FinalAuditReport) VisibilityGapBreakdown() (declaredAndVisible, declaredButProseGap, undeclared int) {
	declaredButProseGap = len(r.VisibilityGaps)
	undeclared = len(r.UnresolvedForeshadowing) + len(r.UnresolvedThreads)

	declaredResolvedFS := make(map[string]struct{})
	declaredResolvedPT := make(map[string]struct{})
	for _, ch := range AllChapters {
		for _, fs := range ch.Foreshadowing {
			if fs.Status == "resolved" {
				declaredResolvedFS[fs.Description] = struct{}{}
			}
		}
		for _, pt := range ch.PlotThreads {
			if pt.Status == "resolved" {
				declaredResolvedPT[pt.Title] = struct{}{}
			}
		}
	}
	totalDeclaredResolved := len(declaredResolvedFS) + len(declaredResolvedPT)
	declaredAndVisible = totalDeclaredResolved - declaredButProseGap
	if declaredAndVisible < 0 {
		declaredAndVisible = 0
	}
	return declaredAndVisible, declaredButProseGap, undeclared
}

// isForeshadowingResolvedInProse checks if the payoff chapter's prose text
// contains keywords from the foreshadowing description.
func isForeshadowingResolvedInProse(description string, payoffChapter int, chapters []string) bool {
	if payoffChapter <= 0 || payoffChapter > len(chapters) {
		return true // no prose to check, assume OK
	}
	prose := chapters[payoffChapter-1]
	if strings.TrimSpace(prose) == "" {
		return false
	}

	// Extract keywords from the foreshadowing description
	keywords := extractForeshadowingKeywords(description)
	matchCount := 0
	for _, kw := range keywords {
		if strings.Contains(prose, kw) {
			matchCount++
		}
	}
	// Require at least 1 keyword match for resolution evidence
	return matchCount >= 1
}

// isPlotThreadResolvedInProse checks if a plot thread has visible evidence
// in the resolution chapter's prose.
func isPlotThreadResolvedInProse(title string, resolutionChapter int, chapters []string) bool {
	if resolutionChapter <= 0 || resolutionChapter > len(chapters) {
		return true
	}
	prose := chapters[resolutionChapter-1]
	if strings.TrimSpace(prose) == "" {
		return false
	}

	keywords := splitPlotThreadKeywords(title)
	for _, kw := range keywords {
		if strings.Contains(prose, kw) {
			return true
		}
	}
	return false
}

// extractForeshadowingKeywords extracts search keywords from a foreshadowing
// description by splitting on common delimiters and keeping meaningful substrings.
func extractForeshadowingKeywords(description string) []string {
	var keywords []string
	keywords = append(keywords, description)

	// Extract nouns and meaningful phrases by splitting on common particles
	delimiters := []string{"的", "在", "是", "被", "把", "从", "到", "和", "或", "中"}
	for _, delim := range delimiters {
		if strings.Contains(description, delim) {
			parts := strings.Split(description, delim)
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if len([]rune(p)) >= 2 {
					keywords = append(keywords, p)
				}
			}
		}
	}

	// Also extract 2-character sliding windows
	runes := []rune(description)
	for i := 0; i <= len(runes)-2; i++ {
		pair := string(runes[i : i+2])
		if !containsStringGeneric(delimiters, pair) {
			keywords = append(keywords, pair)
		}
	}

	return keywords
}

// containsStringGeneric checks if a string slice contains a specific string.
func containsStringGeneric(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

// ── Goal drift evaluation ───────────────────────────────────────

func evaluateGoalDrift(goal NarrativeGoal) (GoalDrift, knowledge.Write) {
	var scentLevels []float64
	for _, ch := range AllChapters {
		if ch.Number >= goal.TargetWindowStart && ch.Number <= goal.TargetWindowEnd {
			scentLevels = append(scentLevels, ch.ScentLevel)
		}
	}

	gd := GoalDrift{
		Title:       goal.Title,
		DriftStatus: "on_track",
	}

	if len(scentLevels) == 0 {
		gd.Detail = "no chapters in target window"
		return gd, knowledge.Write{}
	}

	minScent := 1.0
	maxScent := 0.0
	for _, s := range scentLevels {
		if s < minScent {
			minScent = s
		}
		if s > maxScent {
			maxScent = s
		}
	}
	gd.MinScent = minScent
	gd.MaxScent = maxScent

	switch {
	case minScent >= 0.85:
		gd.DriftStatus = "on_track"
	case minScent >= 0.5:
		gd.DriftStatus = "minor_drift"
	default:
		gd.DriftStatus = "major_drift"
	}
	gd.Detail = fmt.Sprintf("scent range [%.2f, %.2f] across ch%d-ch%d",
		minScent, maxScent, goal.TargetWindowStart, goal.TargetWindowEnd)

	// Build knowledge write updating the goal's drift status.
	updated := goal
	updated.DriftStatus = gd.DriftStatus
	updated.DriftDetail = gd.Detail

	return gd, NewNarrativeGoal(updated)
}

// runWEFinalAudit queries the World Engine for a full audit, including P3
// health/intervention/granularity findings. Tries world_full_audit.py first,
// then falls back to event_log_audit.py, then inline.
func (p *Plugin) runWEFinalAudit(ctx context.Context) ([]CognitiveClosureGap, []NeverRevealFactLeak) {
	if p.worldEngineDB == "" || p.worldEngineProject == "" || p.weProvider == nil {
		return nil, nil
	}

	// ── Try world_full_audit via provider (P3: full health + intervention + granularity) ──
	weResult, err := p.weProvider.RunFinalAudit(ctx)
	if err == nil && weResult != nil {
		// Store parsed result on plugin for completedHook to consume
		p.lastFullAuditReport = &struct {
			OK            bool   `json:"ok"`
			WorldID       string `json:"world_id"`
			Status        string `json:"status"`
			InputHash     string `json:"input_hash"`
			EventHeadHash string `json:"event_head_hash"`
			AuditReport   struct {
				WorldID               string                 `json:"world_id"`
				Status                string                 `json:"status"`
				HealthReport          json.RawMessage        `json:"health_report"`
				ChapterAudit          json.RawMessage        `json:"chapter_audit"`
				InterventionProposals []InterventionProposal `json:"intervention_proposals"`
				Suggestions           []AuditSuggestion      `json:"suggestions"`
				CriticalCount         int                    `json:"critical_count"`
				WarningCount          int                    `json:"warning_count"`
				InfoCount             int                    `json:"info_count"`
				InputHash             string                 `json:"input_hash"`
				EventHeadHash         string                 `json:"event_head_hash"`
			} `json:"audit_report"`
			// Legacy flat fields
			CognitiveGaps         []CognitiveClosureGap  `json:"cognitive_gaps"`
			NeverRevealLeaks      []NeverRevealFactLeak  `json:"never_reveal_leaks"`
			HealthReport          json.RawMessage        `json:"health_report"`
			InterventionProposals []InterventionProposal `json:"intervention_proposals"`
			GranularityFindings   []GranularityFinding   `json:"granularity_findings"`
			SelfHealSuggestions   []AuditSuggestion      `json:"self_heal_suggestions"`
		}{
			OK:            weResult.OK,
			WorldID:       weResult.WorldID,
			Status:        weResult.Status,
			InputHash:     weResult.InputHash,
			EventHeadHash: weResult.EventHeadHash,
			AuditReport: struct {
				WorldID               string                 `json:"world_id"`
				Status                string                 `json:"status"`
				HealthReport          json.RawMessage        `json:"health_report"`
				ChapterAudit          json.RawMessage        `json:"chapter_audit"`
				InterventionProposals []InterventionProposal `json:"intervention_proposals"`
				Suggestions           []AuditSuggestion      `json:"suggestions"`
				CriticalCount         int                    `json:"critical_count"`
				WarningCount          int                    `json:"warning_count"`
				InfoCount             int                    `json:"info_count"`
				InputHash             string                 `json:"input_hash"`
				EventHeadHash         string                 `json:"event_head_hash"`
			}{
				WorldID:       weResult.WorldID,
				Status:        weResult.Status,
				HealthReport:  weResult.HealthReport,
				ChapterAudit:  weResult.ChapterAudit,
				CriticalCount: weResult.CriticalCount,
				WarningCount:  weResult.WarningCount,
				InfoCount:     weResult.InfoCount,
				InputHash:     weResult.InputHash,
				EventHeadHash: weResult.EventHeadHash,
			},
		}

		// Cognitive gaps / never-reveal leaks — run legacy for those
		cognitiveGaps, neverRevealLeaks := p.runWEFinalAuditLegacy(ctx)
		return cognitiveGaps, neverRevealLeaks
	}

	if err != nil {
		fmt.Printf("  ⚠ world_full_audit via provider failed (%v) — falling back\n", err)
	}
	return p.runWEFinalAuditLegacy(ctx)
}

// runWEFinalAuditLegacy falls back to event_log_audit.py for backward compatibility.
func (p *Plugin) runWEFinalAuditLegacy(ctx context.Context) ([]CognitiveClosureGap, []NeverRevealFactLeak) {
	if p.worldEngineDB == "" || p.worldEngineProject == "" {
		return nil, nil
	}

	ctxWithTimeout, cancel := p.withWETimeout(ctx)
	defer cancel()

	script := p.worldEngineProject + "/scripts/event_log_audit.py"
	args := []string{
		"run", "python", script,
		"--db", p.worldEngineDB,
		"--world", zhongyaoweiWorldID,
		"--json",
	}
	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	p.configureWorldEngineCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("  ⚠ event_log_audit.py failed: %v (stderr: %s) — falling back to inline check\n", err, stderr.String())
		return p.inlineWEFinalAudit()
	}

	var result struct {
		CognitiveGaps []struct {
			GapID                  string `json:"gap_id"`
			Description            string `json:"description"`
			CharacterA             string `json:"character_a"`
			CharacterB             string `json:"character_b"`
			ExpectedClosureChapter int    `json:"expected_closure_chapter"`
		} `json:"cognitive_gaps"`
		NeverRevealLeaks []struct {
			FactDescription string `json:"fact_description"`
			FoundInChapter  int    `json:"found_in_chapter"`
			Evidence        string `json:"evidence"`
		} `json:"never_reveal_leaks"`
	}

	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return p.inlineWEFinalAudit()
	}

	var cognitiveGaps []CognitiveClosureGap
	for _, g := range result.CognitiveGaps {
		cognitiveGaps = append(cognitiveGaps, CognitiveClosureGap{
			GapID:                  g.GapID,
			Description:            g.Description,
			CharacterA:             g.CharacterA,
			CharacterB:             g.CharacterB,
			ExpectedClosureChapter: g.ExpectedClosureChapter,
		})
	}

	var neverRevealLeaks []NeverRevealFactLeak
	for _, l := range result.NeverRevealLeaks {
		neverRevealLeaks = append(neverRevealLeaks, NeverRevealFactLeak{
			FactDescription: l.FactDescription,
			FoundInChapter:  l.FoundInChapter,
			Evidence:        l.Evidence,
		})
	}

	return cognitiveGaps, neverRevealLeaks
}

// inlineWEFinalAudit performs a lightweight inline audit when the event_log_audit.py
// script is unavailable (graceful degradation).
func (p *Plugin) inlineWEFinalAudit() ([]CognitiveClosureGap, []NeverRevealFactLeak) {
	// Check never-reveal facts against chapter texts —
	// sourced from the canonical registry in never_reveal_facts.go.
	neverRevealFacts := NeverRevealFactDescriptions()

	var neverRevealLeaks []NeverRevealFactLeak
	for i, text := range p.chapters {
		chapterNum := i + 1
		if chapterNum == 21 {
			// Chapter 21 is where the iron box appears — check it doesn't reveal contents
			continue
		}
		for _, fact := range neverRevealFacts {
			keywords := extractNeverRevealKeywords(fact)
			for _, kw := range keywords {
				if strings.Contains(text, kw) {
					neverRevealLeaks = append(neverRevealLeaks, NeverRevealFactLeak{
						FactDescription: fact,
						FoundInChapter:  chapterNum,
						Evidence:        fmt.Sprintf("keyword '%s' found in ch%02d text", kw, chapterNum),
					})
					break
				}
			}
		}
	}

	// Check cognitive closure: verify key cognitive gaps are closed by chapter 24
	cognitiveGaps := p.checkCognitiveClosureGaps()

	return cognitiveGaps, neverRevealLeaks
}

// checkCognitiveClosureGaps verifies that all cognitive gaps between characters
// are properly closed by their expected resolution chapters.
func (p *Plugin) checkCognitiveClosureGaps() []CognitiveClosureGap {
	// Define expected cognitive closures from the story outline
	expectedClosures := []struct {
		gapID       string
		description string
		charA       string
		charB       string
		expectedCh  int
	}{
		{
			gapID: "cg_song_letter", description: "宋晚不知道信是写给她的",
			charA: "宋晚", charB: "江辞", expectedCh: 23,
		},
		{
			gapID: "cg_song_prescription", description: "宋晚不知道药方是为她调的",
			charA: "宋晚", charB: "江辞", expectedCh: 23,
		},
		{
			gapID: "cg_song_station", description: "宋晚不知道江辞去了车站",
			charA: "宋晚", charB: "江辞", expectedCh: 24,
		},
		{
			gapID: "cg_song_wedding", description: "宋晚不知道江辞去了婚礼",
			charA: "宋晚", charB: "江辞", expectedCh: 24,
		},
		{
			gapID: "cg_song_medicine_box", description: "宋晚不知道药盒被当成苏念北送的",
			charA: "宋晚", charB: "江辞", expectedCh: 24,
		},
		{
			gapID: "cg_jiang_medicine_box", description: "江辞不知道药盒是宋晚送的",
			charA: "江辞", charB: "宋晚", expectedCh: 24,
		},
	}

	var gaps []CognitiveClosureGap
	chapterCount := len(p.chapters)

	for _, ec := range expectedClosures {
		if chapterCount >= ec.expectedCh {
			// Chapter was generated — check if the gap was closed
			// For inline check, verify the expected chapter text contains closure evidence
			closed := p.isCognitiveGapClosedInline(ec.gapID, ec.expectedCh)
			if !closed {
				gaps = append(gaps, CognitiveClosureGap{
					GapID:                  ec.gapID,
					Description:            ec.description,
					CharacterA:             ec.charA,
					CharacterB:             ec.charB,
					ExpectedClosureChapter: ec.expectedCh,
				})
			}
		}
	}

	return gaps
}

// isCognitiveGapClosedInline checks if a cognitive gap is closed by searching
// for closure evidence in the corresponding chapter text.
func (p *Plugin) isCognitiveGapClosedInline(gapID string, expectedChapter int) bool {
	idx := expectedChapter - 1
	if idx < 0 || idx >= len(p.chapters) {
		return false
	}
	text := p.chapters[idx]

	closureKeywords := map[string][]string{
		"cg_song_letter":        {"信", "信封", "药方", "十六岁", "调的方子"},
		"cg_song_prescription":  {"药方", "调", "她的体质", "加减"},
		"cg_song_station":       {"车站", "柱子", "送她", "候车室"},
		"cg_song_wedding":       {"婚礼", "酒店", "红包", "街对面", "淋雨"},
		"cg_song_medicine_box":  {"药盒", "没拆", "六年", "署名"},
		"cg_jiang_medicine_box": {"药盒", "没拆", "六年"},
	}

	keywords, ok := closureKeywords[gapID]
	if !ok {
		return true // unknown gap, assume closed
	}

	matchCount := 0
	for _, kw := range keywords {
		if strings.Contains(text, kw) {
			matchCount++
		}
	}
	return matchCount >= 2 // at least 2 keywords needed for confirmation
}

// extractNeverRevealKeywords returns search keywords for a never-reveal fact.
func extractNeverRevealKeywords(fact string) []string {
	switch {
	case strings.Contains(fact, "铁盒子"):
		return []string{"铁盒子里", "铁盒子里", "铁盒子装", "盒子里面是", "盒子里是"}
	case strings.Contains(fact, "划掉"):
		return []string{"划掉的那行字是", "划掉的那行", "日记上划掉", "写的什么"}
	case strings.Contains(fact, "保温杯的主人"):
		return []string{"保温杯的主人", "拧开保温杯的人", "那个保温杯是"}
	}
	return nil
}
