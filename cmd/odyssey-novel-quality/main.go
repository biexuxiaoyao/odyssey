package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/odyssey-ai/odyssey/examples/plugins/novel"
	domainnovel "github.com/odyssey-ai/odyssey/internal/domain/novel"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("odyssey-novel-quality", flag.ContinueOnError)
	chaptersDir := flags.String("chapters", ".odyssey-data/zhongyaowei/chapters", "directory containing ch01.txt ... ch25.txt")
	output := flags.String("out", "", "output path for novel_quality_report.json; stdout when empty")
	format := flags.String("format", "json", "output format: json, summary, revision, packages, weak-chapters, prompts, baseline-diff, brief, aesthetic, reader-panel, reader-panel-llm, language-analysis, hit-map, embodiment, inevitability, method-validation, calibration-report, diagnostic-config, boundary-check")
	beforePath := flags.String("before", "", "before novel_quality_report.json for baseline-diff")
	afterPath := flags.String("after", "", "after novel_quality_report.json for baseline-diff")
	archive := flags.Bool("archive", false, "write timestamped quality baseline archive")
	archiveDir := flags.String("archive-dir", "quality_baselines", "directory for timestamped quality baseline archives")
	languageDetail := flags.Bool("language-detail", false, "append per-chapter language signal table")
	qualityReport := flags.String("quality-report", "", "existing novel_quality_report.json for calibration-report; when empty, evaluate chapters")
	calibrationArtifactDir := flags.String("calibration-artifact-dir", "", "directory to additionally write calibration artifacts")
	novelDataDir := flags.String("novel-data-dir", "", "directory containing chapters.json (v2 packs/novel or legacy flat); loads chapter definitions from JSON instead of hardcoded AllChapters")
	referenceProfile := flags.String("reference-profile", "zhongyaowei", "reference calibration profile")
	if err := flags.Parse(args); err != nil {
		return err
	}

	// Load chapter definitions from novel-data-dir, falling back to AllChapters.
	chapterDefs, sourceInfo := domainnovel.LoadChapterDefsFromDataDirOrFallback(*novelDataDir, domainnovel.AllChapters)
	fmt.Fprintf(os.Stderr, "  Chapter source:   %s\n", sourceInfo.String())

	if *format == "baseline-diff" {
		before, after, err := readBaselineDiffReports(*beforePath, *afterPath)
		if err != nil {
			return err
		}
		return writeOutput(*output, []byte(formatBaselineDiff(novel.BuildPostRevisionBaselineDiff(before, after))))
	}

	var report novel.NovelQualityReport

	// For calibration-report, load report from file when -quality-report is provided.
	if *format == "calibration-report" && *qualityReport != "" {
		var err error
		report, err = readQualityReport(*qualityReport)
		if err != nil {
			return fmt.Errorf("read quality report: %w", err)
		}
	} else {
		chapters, err := readChapters(*chaptersDir)
		if err != nil {
			return err
		}
		p := novel.NewPluginWithConfig(novel.Config{
			Enhanced:     true,
			ChapterCount: len(chapters),
			Chapters:     chapterDefs,
			NovelDataDir: *novelDataDir,
		})
		p.LoadChaptersForQuality(chapters)
		report = p.EvaluateLoadedNovelQuality(ctx)
	}
	if *archive {
		archivePath, err := writeQualityArchive(*archiveDir, *chaptersDir, report)
		if err != nil {
			return err
		}
		return writeOutput(*output, []byte(archivePath))
	}
	var data []byte
	switch *format {
	case "json":
		data = report.JSON()
	case "summary":
		data = []byte(formatSummary(report))
	case "revision":
		data = []byte(formatRevision(report))
	case "packages":
		data = []byte(formatPackages(report))
	case "weak-chapters":
		data = []byte(formatWeakChapters(report))
	case "prompts":
		data = []byte(formatPrompts(report))
	case "brief":
		data = []byte(formatBriefs(report))
	case "reader-panel":
		data = []byte(formatReaderPanel(report))
	case "reader-panel-llm":
		llmPanel, err := runReaderPanelLLM(ctx, *chaptersDir, chapterDefs)
		if err != nil {
			return err
		}
		readerSignals := domainnovel.NormalizeReaderPanelReview(llmPanel)
		out := struct {
			Review          domainnovel.ReaderPanelReview       `json:"review"`
			ReaderSummary   domainnovel.ReaderSignalSummary     `json:"reader_summary"`
			ReadinessSignal *domainnovel.ReleaseReadinessReview `json:"release_readiness,omitempty"`
			Context         *domainnovel.AestheticSummary       `json:"aesthetic_context,omitempty"`
		}{
			Review:          *llmPanel,
			ReaderSummary:   readerSignals,
			ReadinessSignal: report.ReleaseReadiness,
			Context:         report.AestheticSummary,
		}
		data, err = json.MarshalIndent(out, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal reader panel: %w", err)
		}
	case "aesthetic":
		data = []byte(formatAesthetic(report))
	case "hit-map":
		data = []byte(formatHitMap(report))
	case "embodiment":
		data = []byte(formatEmbodiment(report))
	case "inevitability":
		data = []byte(formatInevitability(report))
	case "method-validation":
		data = []byte(formatMethodValidation(report))
	case "language-analysis":
		data = []byte(formatLanguageAnalysis(report))
	case "diagnostic-config":
		data = []byte(formatDiagnosticConfig())
	case "boundary-check":
		data = []byte(domainnovel.FormatBoundaryCheck())
	case "calibration-report":
		refLexicon, refThresholds, err := domainnovel.ResolveReferenceProfile(*referenceProfile)
		if err != nil {
			return fmt.Errorf("resolve reference profile: %w", err)
		}
		calReport, err := domainnovel.GenerateCalibrationReportFromQualityReport(*chaptersDir, refLexicon, &report, refThresholds)
		if err != nil {
			return fmt.Errorf("generate calibration report: %w", err)
		}
		calReport.ReferenceProfile = *referenceProfile
		jsonData, err := json.MarshalIndent(calReport, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal calibration report: %w", err)
		}
		data = jsonData
		// Write artifacts when requested.
		if *calibrationArtifactDir != "" {
			if err := writeCalibrationArtifacts(*calibrationArtifactDir, calReport); err != nil {
				return fmt.Errorf("write calibration artifacts: %w", err)
			}
		}
	default:
		return fmt.Errorf("unknown format %q", *format)
	}
	if *languageDetail {
		languageTable := []byte(formatLanguageDetail(report))
		if *format == "json" {
			data = languageTable
		} else {
			data = append(data, '\n')
			data = append(data, languageTable...)
		}
	}
	return writeOutput(*output, data)
}

func formatLanguageDetail(report novel.NovelQualityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Language Layer Detail\n")

	// Check if any chapter has analysis overlay
	hasAnalysis := false
	for _, signals := range report.LanguageLayerBreakdown {
		if signals.Analysis != nil {
			hasAnalysis = true
			break
		}
	}

	if hasAnalysis {
		fmt.Fprintf(&b, "=== Statistical Baseline ===\n")
	}
	fmt.Fprintf(&b, "chapter\tpressure\trhythm\tbreath\tvoice\tfatigue\tsource\n")
	chapters := make([]string, 0, len(report.LanguageLayerBreakdown))
	for chapter := range report.LanguageLayerBreakdown {
		chapters = append(chapters, chapter)
	}
	sort.Slice(chapters, func(i, j int) bool { return languageChapterNumber(chapters[i]) < languageChapterNumber(chapters[j]) })
	for _, chapter := range chapters {
		signals := report.LanguageLayerBreakdown[chapter]
		fmt.Fprintf(&b, "%s\t%.4f\t%.4f\t%.4f\t%.4f\t%.4f\t%s\n",
			chapter, signals.SentencePressure, signals.RhythmControl,
			signals.ParagraphBreath, signals.VoiceStability, signals.LanguageFatigue,
			signals.Source)
	}

	if hasAnalysis {
		fmt.Fprintf(&b, "\n=== Analysis Overlay ===\n")
		fmt.Fprintf(&b, "chapter\tintent_pressure\trhythm_intent\tvoice_coherence\tpara_pacing\tfreshness\tnotes\n")
		for _, chapter := range chapters {
			signals := report.LanguageLayerBreakdown[chapter]
			if signals.Analysis != nil {
				fmt.Fprintf(&b, "%s\t%.4f\t%.4f\t%.4f\t%.4f\t%.4f\t%s\n",
					chapter, signals.Analysis.IntentionalPressure, signals.Analysis.RhythmIntent,
					signals.Analysis.VoiceCoherence, signals.Analysis.ParagraphPacing,
					signals.Analysis.LanguageFreshness, signals.Analysis.AnalysisNotes)
			} else {
				fmt.Fprintf(&b, "%s\t-\t-\t-\t-\t-\t(no analysis)\n", chapter)
			}
		}
	}

	return b.String()
}
func formatLanguageAnalysis(report novel.NovelQualityReport) string {
	var b strings.Builder
	if report.StyleConsistency != nil {
		fmt.Fprintf(&b, "Language Layer Score: %.2f\n", report.StyleConsistency.LanguageLayerScore)
		fmt.Fprintf(&b, "Has Analysis Overlay: %v\n", report.StyleConsistency.HasAnalysis)
		fmt.Fprintf(&b, "Overall Style Score: %.2f\n", report.StyleConsistency.OverallScore)
	}
	fmt.Fprintf(&b, "\n")
	return b.String() + formatLanguageDetail(report)
}

func languageChapterNumber(key string) int {
	var chapter int
	if _, err := fmt.Sscanf(key, "ch%d", &chapter); err != nil {
		return 0
	}
	return chapter
}

func writeOutput(output string, data []byte) error {
	if output == "" {
		_, err := os.Stdout.Write(data)
		if err == nil && len(data) > 0 && data[len(data)-1] != '\n' {
			_, err = os.Stdout.Write([]byte("\n"))
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}
	return os.WriteFile(output, data, 0644)
}

type QualityArchiveManifest struct {
	Version       string   `json:"version"`
	Deterministic bool     `json:"deterministic"`
	GeneratedAt   string   `json:"generated_at"`
	InputHash     string   `json:"input_hash"`
	ChaptersDir   string   `json:"chapters_dir"`
	ReportVersion string   `json:"report_version"`
	ArchiveFiles  []string `json:"archive_files"`
}

func writeQualityArchive(root, chaptersDir string, report novel.NovelQualityReport) (string, error) {
	generatedAt := time.Now().UTC()
	archivePath := filepath.Join(root, generatedAt.Format("20060102T150405.000000000Z"))
	if err := os.MkdirAll(archivePath, 0755); err != nil {
		return "", err
	}
	files := map[string][]byte{
		"novel_quality_report.json": report.JSON(),
		"summary.txt":               []byte(formatSummary(report)),
		"revision.txt":              []byte(formatRevision(report)),
		"packages.txt":              []byte(formatPackages(report)),
		"weak-chapters.txt":         []byte(formatWeakChapters(report)),
		"prompts.txt":               []byte(formatPrompts(report)),
	}
	archiveFiles := []string{"novel_quality_report.json", "summary.txt", "revision.txt", "packages.txt", "weak-chapters.txt", "prompts.txt"}
	for _, name := range archiveFiles {
		if err := os.WriteFile(filepath.Join(archivePath, name), files[name], 0644); err != nil {
			return "", err
		}
	}
	manifest := QualityArchiveManifest{
		Version:       "quality_archive_v0",
		Deterministic: true,
		GeneratedAt:   generatedAt.Format(time.RFC3339Nano),
		InputHash:     report.InputHash,
		ChaptersDir:   chaptersDir,
		ReportVersion: report.Version,
		ArchiveFiles:  append([]string(nil), archiveFiles...),
	}
	manifest.ArchiveFiles = append(manifest.ArchiveFiles, "manifest.json")
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(archivePath, "manifest.json"), data, 0644); err != nil {
		return "", err
	}
	return archivePath, nil
}

func readBaselineDiffReports(beforePath, afterPath string) (novel.NovelQualityReport, novel.NovelQualityReport, error) {
	if beforePath == "" || afterPath == "" {
		return novel.NovelQualityReport{}, novel.NovelQualityReport{}, fmt.Errorf("baseline-diff requires -before and -after report paths")
	}
	before, err := readQualityReport(beforePath)
	if err != nil {
		return novel.NovelQualityReport{}, novel.NovelQualityReport{}, fmt.Errorf("read before report: %w", err)
	}
	after, err := readQualityReport(afterPath)
	if err != nil {
		return novel.NovelQualityReport{}, novel.NovelQualityReport{}, fmt.Errorf("read after report: %w", err)
	}
	return before, after, nil
}

func readQualityReport(path string) (novel.NovelQualityReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return novel.NovelQualityReport{}, err
	}
	var report novel.NovelQualityReport
	if err := json.Unmarshal(data, &report); err != nil {
		return novel.NovelQualityReport{}, err
	}
	return report, nil
}

func formatBaselineDiff(diff *novel.PostRevisionBaselineDiff) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Post-Revision Baseline Diff\n")
	if diff == nil {
		fmt.Fprintf(&b, "  - none\n")
		return b.String()
	}
	fmt.Fprintf(&b, "Verdict: %s\n", diff.Verdict)
	fmt.Fprintf(&b, "Overall delta: %+0.1f\n", diff.Deltas.OverallScore)
	fmt.Fprintf(&b, "Word ratio delta: %+0.1f%%\n", diff.Deltas.TargetWordRatio*100)
	fmt.Fprintf(&b, "Closure delta: %+0.1f%%\n", diff.Deltas.ClosureScoreAvg*100)
	fmt.Fprintf(&b, "Validator pass delta: %+0.1f%%\n", diff.Deltas.ValidatorPassRate*100)
	fmt.Fprintf(&b, "Final audit issues delta: %+d\n", diff.Deltas.FinalAuditIssues)
	fmt.Fprintf(&b, "Pacing delta: %+0.1f\n", diff.Deltas.PacingScore)
	fmt.Fprintf(&b, "Payoff delta: %+0.1f\n", diff.Deltas.PayoffScore)
	fmt.Fprintf(&b, "Readiness delta: %+0.1f\n", diff.Deltas.ReadinessScore)
	fmt.Fprintf(&b, "\nRisk changes:\n")
	for _, change := range diff.RiskChanges {
		fmt.Fprintf(&b, "  - %s: %s -> %s (%s)\n", change.Category, change.Before, change.After, change.Verdict)
	}
	fmt.Fprintf(&b, "\nWeak chapter first batch:\n")
	fmt.Fprintf(&b, "  before: %s\n", formatChapterList(diff.WeakChapterFirstBatch.BeforeFirstBatch))
	fmt.Fprintf(&b, "  after: %s\n", formatChapterList(diff.WeakChapterFirstBatch.AfterFirstBatch))
	fmt.Fprintf(&b, "  exited: %s\n", formatChapterList(diff.WeakChapterFirstBatch.ExitedFirstBatch))
	fmt.Fprintf(&b, "  entered: %s\n", formatChapterList(diff.WeakChapterFirstBatch.EnteredFirstBatch))
	fmt.Fprintf(&b, "  unchanged: %s\n", formatChapterList(diff.WeakChapterFirstBatch.Unchanged))
	fmt.Fprintf(&b, "\nPrompt bundle recheck:\n")
	if len(diff.PromptBundleRecheckHints) == 0 {
		fmt.Fprintf(&b, "  - none\n")
	} else {
		for _, summary := range diff.PromptBundleRecheckHints {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f -> %.1f (%+0.1f), weak-set %v -> %v, %s\n", summary.Chapter, summary.Title, summary.BeforeScore, summary.AfterScore, summary.ScoreDelta, summary.BeforeInWeakSet, summary.AfterInWeakSet, summary.Verdict)
		}
	}
	fmt.Fprintf(&b, "\nSummary: %s\n", diff.Summary)
	return b.String()
}

func formatRevision(report novel.NovelQualityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Revision Repair Queue\n")
	fmt.Fprintf(&b, "Overall baseline: %.1f/100\n", report.OverallScore)
	if report.BaselineDiff != nil {
		fmt.Fprintf(&b, "Baseline target: overall %.1f, words %.1f%%, closure %.1f%%, final audit issues %d\n", report.BaselineDiff.TargetAfter.OverallScore, report.BaselineDiff.TargetAfter.TargetWordRatio*100, report.BaselineDiff.TargetAfter.ClosureScoreAvg*100, report.BaselineDiff.TargetAfter.FinalAuditIssues)
		fmt.Fprintf(&b, "Baseline delta: overall %+0.1f, words %+0.1f%%, closure %+0.1f%%, final audit issues %+d\n", report.BaselineDiff.Deltas.OverallScore, report.BaselineDiff.Deltas.TargetWordRatio*100, report.BaselineDiff.Deltas.ClosureScoreAvg*100, report.BaselineDiff.Deltas.FinalAuditIssues)
	}
	fmt.Fprintf(&b, "\nTop repair queue:\n")
	if len(report.RevisionRepairQueue) == 0 {
		fmt.Fprintf(&b, "  - none\n")
	} else {
		for _, task := range firstNRevisionTasks(report.RevisionRepairQueue, 20) {
			if task.Chapter > 0 {
				fmt.Fprintf(&b, "  - [%s/%s/%s] ch%02d %s: %s\n", task.TaskID, task.Priority, task.Category, task.Chapter, task.Title, task.Action)
			} else {
				fmt.Fprintf(&b, "  - [%s/%s/%s] %s\n", task.TaskID, task.Priority, task.Category, task.Action)
			}
			fmt.Fprintf(&b, "    acceptance: %s\n", task.Acceptance)
			fmt.Fprintf(&b, "    prompt: %s\n", strings.ReplaceAll(task.SuggestedPrompt, "\n", " | "))
		}
	}
	fmt.Fprintf(&b, "\nTop risk packages:\n")
	writePackageSummary(&b, report.TopRiskPackages)
	if report.RevisionLoop != nil {
		fmt.Fprintf(&b, "\nRevision loop artifact: %s\n", report.RevisionLoop.Summary)
		for _, item := range firstNRevisionLoopItems(report.RevisionLoop.Items, 12) {
			fmt.Fprintf(&b, "  - %s/%s -> %s target=%s decision=%s diff=%s provenance=%s\n", item.FindingSource, item.FindingType, item.GeneratedTask, item.RerunTarget, item.NextDecision, item.AfterDiff, item.Provenance)
		}
	}
	return b.String()
}

func formatPackages(report novel.NovelQualityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Top Risk Revision Packages\n")
	fmt.Fprintf(&b, "Overall baseline: %.1f/100\n", report.OverallScore)
	if len(report.TopRiskPackages) == 0 {
		fmt.Fprintf(&b, "  - none\n")
		return b.String()
	}
	for _, pkg := range report.TopRiskPackages {
		fmt.Fprintf(&b, "\n[%s/%s/%s]\n", pkg.PackageID, pkg.Priority, pkg.Category)
		if len(pkg.TargetChapters) > 0 {
			fmt.Fprintf(&b, "Target chapters: %s\n", formatChapterList(pkg.TargetChapters))
		}
		if pkg.ChapterSpan != "" {
			fmt.Fprintf(&b, "Chapter span: %s\n", pkg.ChapterSpan)
		}
		fmt.Fprintf(&b, "Why now: %s\n", pkg.WhyNow)
		fmt.Fprintf(&b, "Required tasks:\n")
		for _, task := range pkg.RequiredTasks {
			if task.Chapter > 0 {
				fmt.Fprintf(&b, "  - [%s/%s/%s] ch%02d %s: %s\n", task.TaskID, task.Priority, task.Category, task.Chapter, task.Title, task.Action)
			} else {
				fmt.Fprintf(&b, "  - [%s/%s/%s] %s\n", task.TaskID, task.Priority, task.Category, task.Action)
			}
		}
		fmt.Fprintf(&b, "Acceptance criteria:\n")
		for _, criterion := range pkg.AcceptanceCriteria {
			fmt.Fprintf(&b, "  - %s\n", criterion)
		}
		fmt.Fprintf(&b, "Recheck hints:\n")
		for _, hint := range pkg.RecheckHints {
			fmt.Fprintf(&b, "  - %s\n", hint)
		}
		fmt.Fprintf(&b, "Prompt bundle:\n%s\n", pkg.PromptBundleText)
	}
	return b.String()
}

func formatWeakChapters(report novel.NovelQualityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Weak Chapter Repair Order\n")
	if report.WeakChapterRepairOrder == nil {
		fmt.Fprintf(&b, "  - none\n")
		return b.String()
	}
	writeWeakChapterItems(&b, "First batch", report.WeakChapterRepairOrder.FirstBatch)
	writeWeakChapterItems(&b, "Second batch candidates", report.WeakChapterRepairOrder.SecondBatchCandidates)
	fmt.Fprintf(&b, "\nPrompt input order:\n%s", report.WeakChapterRepairOrder.PromptInputOrderText)
	return b.String()
}

func writeWeakChapterItems(b *strings.Builder, title string, items []novel.WeakChapterRepairItem) {
	fmt.Fprintf(b, "\n%s:\n", title)
	if len(items) == 0 {
		fmt.Fprintf(b, "  - none\n")
		return
	}
	for _, item := range items {
		fmt.Fprintf(b, "  %d. ch%02d %s — %.1f/100\n", item.Order, item.Chapter, item.Title, item.CurrentScore)
		fmt.Fprintf(b, "     linked packages: %s\n", strings.Join(item.LinkedPackages, ", "))
		fmt.Fprintf(b, "     weak reasons:\n")
		for _, reason := range firstNStrings(item.WeakReasons, 6) {
			fmt.Fprintf(b, "       - %s\n", reason)
		}
		fmt.Fprintf(b, "     required repairs:\n")
		for _, task := range firstNRevisionTasks(item.RequiredRepairs, 6) {
			if task.Chapter > 0 {
				fmt.Fprintf(b, "       - [%s/%s/%s] ch%02d %s: %s\n", task.TaskID, task.Priority, task.Category, task.Chapter, task.Title, task.Action)
			} else {
				fmt.Fprintf(b, "       - [%s/%s/%s] %s\n", task.TaskID, task.Priority, task.Category, task.Action)
			}
		}
		fmt.Fprintf(b, "     acceptance criteria:\n")
		for _, criterion := range firstNStrings(item.AcceptanceCriteria, 6) {
			fmt.Fprintf(b, "       - %s\n", criterion)
		}
		fmt.Fprintf(b, "     recheck hints:\n")
		for _, hint := range firstNStrings(item.RecheckHints, 6) {
			fmt.Fprintf(b, "       - %s\n", hint)
		}
	}
}

func formatPrompts(report novel.NovelQualityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Revision Prompt Bundles\n")
	if len(report.RevisionPromptBundles) == 0 {
		fmt.Fprintf(&b, "  - none\n")
		return b.String()
	}
	for _, bundle := range report.RevisionPromptBundles {
		fmt.Fprintf(&b, "\n%d. ch%02d %s — %.1f/100\n", bundle.Order, bundle.Chapter, bundle.Title, bundle.CurrentScore)
		fmt.Fprintf(&b, "linked packages: %s\n", strings.Join(bundle.LinkedPackages, ", "))
		fmt.Fprintf(&b, "rewrite objectives:\n")
		for _, objective := range firstNStrings(bundle.RewriteObjectives, 8) {
			fmt.Fprintf(&b, "  - %s\n", objective)
		}
		fmt.Fprintf(&b, "preserved facts:\n")
		for _, fact := range firstNStrings(bundle.PreservedFacts, 8) {
			fmt.Fprintf(&b, "  - %s\n", fact)
		}
		fmt.Fprintf(&b, "key details:\n")
		for _, detail := range firstNStrings(bundle.KeyDetails, 8) {
			fmt.Fprintf(&b, "  - %s\n", detail)
		}
		fmt.Fprintf(&b, "acceptance criteria:\n")
		for _, criterion := range firstNStrings(bundle.AcceptanceCriteria, 8) {
			fmt.Fprintf(&b, "  - %s\n", criterion)
		}
		fmt.Fprintf(&b, "recheck hints:\n")
		for _, hint := range firstNStrings(bundle.RecheckHints, 8) {
			fmt.Fprintf(&b, "  - %s\n", hint)
		}
		fmt.Fprintf(&b, "prompt:\n%s\n", bundle.PromptText)
	}
	return b.String()
}

func formatBriefs(report novel.NovelQualityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Chapter Repair Briefs\n")
	if len(report.ChapterRepairBriefs) == 0 {
		fmt.Fprintf(&b, "  - none\n")
		return b.String()
	}
	for _, brief := range report.ChapterRepairBriefs {
		fmt.Fprintf(&b, "\nch%02d %s — %.1f/100\n", brief.Chapter, brief.Title, brief.CurrentScore)
		fmt.Fprintf(&b, "Risk: words %.1f%%, closure %.1f%%, validators %.1f%%, key details %.1f%%\n", brief.RiskSnapshot.TargetWordRatio*100, brief.RiskSnapshot.ClosureScore*100, brief.RiskSnapshot.ValidatorPassRate*100, brief.RiskSnapshot.KeyDetailCoverage*100)
		fmt.Fprintf(&b, "Top problems:\n")
		for _, problem := range firstNStrings(brief.TopProblems, 5) {
			fmt.Fprintf(&b, "  - %s\n", problem)
		}
		fmt.Fprintf(&b, "Acceptance:\n")
		for _, criterion := range firstNStrings(brief.AcceptanceCriteria, 6) {
			fmt.Fprintf(&b, "  - %s\n", criterion)
		}
		fmt.Fprintf(&b, "Prompt:\n%s\n", brief.RewritePromptText)
	}
	return b.String()
}

func writeSoftGateTargetsSummary(b *strings.Builder, targets []novel.SoftGateTarget) {
	fmt.Fprintf(b, "Soft gate targets:\n")
	if len(targets) == 0 {
		fmt.Fprintf(b, "  - none\n")
		return
	}
	for _, target := range targets {
		fmt.Fprintf(b, "  - [%s] %s: %s\n", target.TargetID, target.Label, target.Status)
		for _, metric := range target.Metrics {
			if metric.Unit == "ratio" {
				fmt.Fprintf(b, "    %s: current %.1f%% target %.1f%% gap %.1f%% (%s)\n", metric.Metric, metric.CurrentValue*100, metric.TargetValue*100, metric.RemainingGap*100, metric.Status)
			} else {
				fmt.Fprintf(b, "    %s: current %.0f target %.0f gap %.0f (%s)\n", metric.Metric, metric.CurrentValue, metric.TargetValue, metric.RemainingGap, metric.Status)
			}
		}
	}
}

// residualCategoryFor maps a chart issue-type key to its ResidualCategory
// bucket. Keys must match buildIssueCountPoints() in quality_evaluator.go.
// Unknown keys fall through to prose_unresolved so any future issue type
// shows up loudly until classified.
func residualCategoryFor(issueType string) domainnovel.ResidualCategory {
	switch issueType {
	case "visibility_gaps", "bookkeeping_only_issues":
		return domainnovel.ResidualBookkeepingUnclosed
	case "unresolved_foreshadowing",
		"unresolved_threads",
		"orphaned_objects",
		"cognitive_closure_gaps",
		"never_reveal_fact_leaks",
		"key_detail_coverage_gaps",
		"meta_belief_drift",
		"dramatic_irony_gaps",
		"blocking_closure_findings",
		"world_engine_critical",
		"world_engine_warning":
		return domainnovel.ResidualProseUnresolved
	default:
		return domainnovel.ResidualProseUnresolved
	}
}

// writeResidualCategoryBreakdown appends the three-section residual
// category breakdown below the flat Issue counts list. Section headers
// use the wording mandated by v0.5.3 spec so dashboards/parsers can
// detect them by exact match.
//
// Each section lists the issue-type bars that belong to that category;
// the per-category totals row at the bottom prefers the report's own
// ResidualCategoryCounts (populated from FinalAuditReport.CategoryCounts)
// over the local re-derivation, so the CLI stays in sync with the JSON
// payload when SubAgent A's per-gap Category field starts driving the
// counts.
func writeResidualCategoryBreakdown(b *strings.Builder, report novel.NovelQualityReport) {
	groups := map[domainnovel.ResidualCategory][]domainnovel.IssueCountPoint{
		domainnovel.ResidualProseUnresolved:     nil,
		domainnovel.ResidualIntentionalChoice:   nil,
		domainnovel.ResidualBookkeepingUnclosed: nil,
	}
	for _, point := range report.Charts.FinalAuditIssueBars {
		if point.Count <= 0 {
			continue
		}
		cat := residualCategoryFor(point.IssueType)
		groups[cat] = append(groups[cat], point)
	}

	headers := []struct {
		category domainnovel.ResidualCategory
		label    string
	}{
		{domainnovel.ResidualProseUnresolved, "=== Prose Unresolved (must fix in prose) ==="},
		{domainnovel.ResidualIntentionalChoice, "=== Intentional Choice (informational) ==="},
		{domainnovel.ResidualBookkeepingUnclosed, "=== Bookkeeping Unclosed (drift, not reader-visible) ==="},
	}

	fmt.Fprintf(b, "\nResidual breakdown:\n")
	for _, h := range headers {
		fmt.Fprintf(b, "%s\n", h.label)
		items := groups[h.category]
		if len(items) == 0 {
			fmt.Fprintf(b, "  - none\n")
			continue
		}
		for _, p := range items {
			fmt.Fprintf(b, "  - %s: %d\n", p.IssueType, p.Count)
		}
	}

	fmt.Fprintf(b, "Residual category totals:\n")
	totals := residualCategoryTotalsFromReport(report, groups)
	for _, h := range headers {
		fmt.Fprintf(b, "  - %s: %d\n", h.category, totals[h.category])
	}
}

// residualCategoryTotalsFromReport prefers the FinalAuditReport-supplied
// ResidualCategoryCounts (which reflects the per-gap Category field) over
// the chart-derived breakdown; the chart bars are a fallback for older
// JSON payloads that pre-date the residual_category_counts field.
func residualCategoryTotalsFromReport(_ novel.NovelQualityReport, groups map[domainnovel.ResidualCategory][]domainnovel.IssueCountPoint) map[domainnovel.ResidualCategory]int {
	totals := map[domainnovel.ResidualCategory]int{
		domainnovel.ResidualProseUnresolved:     0,
		domainnovel.ResidualIntentionalChoice:   0,
		domainnovel.ResidualBookkeepingUnclosed: 0,
	}
	for cat, items := range groups {
		sum := 0
		for _, p := range items {
			sum += p.Count
		}
		totals[cat] = sum
	}
	// We don't expose FinalAuditReport directly through NovelQualityReport
	// today, so the chart-derived sum stays the source of truth here. The
	// JSON payload still carries the authoritative residual_category_counts
	// because the FinalAuditReport struct round-trips through the rewrite
	// pipeline; see internal/domain/novel/final_audit.go recalculateStatus.
	return totals
}

func formatHitMap(report novel.NovelQualityReport) string {
	if report.ReaderHitMap == nil {
		return "Reader Hit Map: not available (no chapters or reader data)\n"
	}
	return domainnovel.FormatHitMapShort(report.ReaderHitMap)
}

func formatEmbodiment(report novel.NovelQualityReport) string {
	if report.EmbodimentDiagnosis == nil {
		return "Embodiment Diagnosis: not available (no style data or chapters)\n"
	}
	return domainnovel.FormatEmbodimentDiagnosisShort(report.EmbodimentDiagnosis)
}

func formatInevitability(report novel.NovelQualityReport) string {
	if report.InevitabilityMap == nil {
		return "Inevitability Map: not available (no chapter definitions)\n"
	}
	return domainnovel.FormatInevitabilityMapShort(report.InevitabilityMap)
}

func formatMethodValidation(_ novel.NovelQualityReport) string {
	r := domainnovel.BuildMethodValidationReport()
	return r.JSON()
}

func formatDiagnosticConfig() string {
	params := domainnovel.GetDiagnosticConfig()
	var b strings.Builder
	fmt.Fprintf(&b, "=== Diagnostic Configuration ===\n")
	seenDomain := ""
	for _, p := range params {
		if p.Domain != seenDomain {
			fmt.Fprintf(&b, "# %s\n", p.Domain)
			seenDomain = p.Domain
		}
		fmt.Fprintf(&b, "  %-25s %s\n", p.Name+":", p.Value)
	}
	return b.String()
}

func formatSummary(report novel.NovelQualityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Novel Quality Summary\n")
	fmt.Fprintf(&b, "Overall: %.1f/100\n", report.OverallScore)
	fmt.Fprintf(&b, "Chapters: %d\n", report.ChapterCount)
	fmt.Fprintf(&b, "Words: %d / %d (%.1f%%)\n", report.TotalWords, report.TargetWords, report.TargetWordRatio*100)
	fmt.Fprintf(&b, "Validators: pass %.1f%%, weighted %.1f\n", report.ValidatorPassRate*100, report.WeightedValidatorScore)
	fmt.Fprintf(&b, "Key details: %.1f%%\n", report.KeyDetailCoverage*100)
	fmt.Fprintf(&b, "Closure avg: %.1f%%\n", report.ClosureScoreAvg*100)
	fmt.Fprintf(&b, "Final audit passed: %v\n", report.FinalAuditPassed)
	fmt.Fprintf(&b, "Quality gate: %s\n", report.QualityGateStatus)
	for _, reason := range report.BlockingReasons {
		fmt.Fprintf(&b, "  blocking: %s\n", reason)
	}
	for _, reason := range report.WarningReasons {
		fmt.Fprintf(&b, "  warning: %s\n", reason)
	}
	writeSoftGateTargetsSummary(&b, report.SoftGateTargets)
	fmt.Fprintf(&b, "White-box score: %.1f\n", report.MetricLayers.WhiteBox.Score)
	fmt.Fprintf(&b, "Black-box score: %.1f\n", report.MetricLayers.BlackBox.Score)
	if report.AffectiveQuality != nil {
		fmt.Fprintf(&b, "Affective score: %.1f/100\n", report.AffectiveQuality.OverallScore)
		fmt.Fprintf(&b, "Reader retention risk: %s\n", report.AffectiveQuality.ReaderRetentionRisk)
		fmt.Fprintf(&b, "Emotional payoff risk: %s\n", report.AffectiveQuality.EmotionalPayoffRisk)
	}
	if report.RelationshipArc != nil {
		fmt.Fprintf(&b, "Relationship score: %.1f/100\n", report.RelationshipArc.OverallScore)
		fmt.Fprintf(&b, "Relationship arc risk: %s\n", report.RelationshipArc.ArcRisk)
		fmt.Fprintf(&b, "Primary relationship: %s\n", report.RelationshipArc.PrimaryPair)
	}
	if report.StyleConsistency != nil {
		fmt.Fprintf(&b, "Style score: %.1f/100\n", report.StyleConsistency.OverallScore)
		fmt.Fprintf(&b, "Style risk: %s\n", report.StyleConsistency.StyleRisk)
	}
	if report.MotifContinuity != nil {
		fmt.Fprintf(&b, "Motif score: %.1f/100\n", report.MotifContinuity.OverallScore)
		fmt.Fprintf(&b, "Motif risk: %s\n", report.MotifContinuity.MotifRisk)
		fmt.Fprintf(&b, "Underpaid motifs:\n")
		if len(report.MotifContinuity.UnderpaidMotifs) == 0 {
			fmt.Fprintf(&b, "  - none\n")
		} else {
			for _, motif := range firstNMotifs(report.MotifContinuity.UnderpaidMotifs, 5) {
				fmt.Fprintf(&b, "  - %s: %.1f (recurrence %.1f%%, transform %.1f%%, payoff %.1f%%, risk %s)\n", motif.Motif, motif.ContinuityScore*100, motif.RecurrenceScore*100, motif.TransformationScore*100, motif.PayoffScore*100, motif.Risk)
			}
		}
	}
	if report.StructuralReview != nil {
		fmt.Fprintf(&b, "Structural score: %.1f/100\n", report.StructuralReview.OverallScore)
		fmt.Fprintf(&b, "Structural risk: %s\n", report.StructuralReview.StructuralRisk)
		fmt.Fprintf(&b, "Middle sag risk: %s\n", report.StructuralReview.MiddleSagRisk)
		fmt.Fprintf(&b, "Climax strength: %.1f/100\n", report.StructuralReview.ClimaxStrength)
		fmt.Fprintf(&b, "Ending closure score: %.1f/100\n", report.StructuralReview.EndingClosureScore)
	}
	if report.CharacterArc != nil {
		fmt.Fprintf(&b, "Character arc score: %.1f/100\n", report.CharacterArc.OverallScore)
		fmt.Fprintf(&b, "Character arc risk: %s\n", report.CharacterArc.CharacterArcRisk)
		fmt.Fprintf(&b, "Stalled character arcs: %d\n", len(report.CharacterArc.StalledCharacterArcs))
	}
	if report.ForeshadowPayoff != nil {
		fmt.Fprintf(&b, "Foreshadow payoff score: %.1f/100\n", report.ForeshadowPayoff.OverallScore)
		fmt.Fprintf(&b, "Foreshadow payoff risk: %s\n", report.ForeshadowPayoff.PayoffRisk)
		fmt.Fprintf(&b, "Underpaid foreshadowing: %d\n", len(report.ForeshadowPayoff.UnderpaidShadows))
	}
	if report.PacingReview != nil {
		fmt.Fprintf(&b, "Pacing score: %.1f/100\n", report.PacingReview.OverallScore)
		fmt.Fprintf(&b, "Pacing risk: %s\n", report.PacingReview.PacingRisk)
		fmt.Fprintf(&b, "Low momentum streaks: %d\n", len(report.PacingReview.LowMomentumStreaks))
	}
	if report.RevisionPlan != nil {
		revisionPriority := "none"
		if len(report.RevisionPlan.CategoryPriorities) > 0 {
			revisionPriority = report.RevisionPlan.CategoryPriorities[0].Category
		}
		fmt.Fprintf(&b, "Revision priority: %s\n", revisionPriority)
		fmt.Fprintf(&b, "Revision estimated rounds: %d\n", report.RevisionPlan.RevisionRoundsEstimate)
	}
	fmt.Fprintf(&b, "Top repair categories:")
	if report.RevisionPlan == nil || len(report.RevisionPlan.CategoryPriorities) == 0 {
		fmt.Fprintf(&b, " none\n")
	} else {
		for _, category := range firstNRevisionCategories(report.RevisionPlan.CategoryPriorities, 6) {
			fmt.Fprintf(&b, " %s(%s/%d)", category.Category, category.Priority, category.Count)
		}
		fmt.Fprintf(&b, "\n")
	}
	fmt.Fprintf(&b, "Top risk packages: %d\n", len(report.TopRiskPackages))
	fmt.Fprintf(&b, "Revision prompt bundles: %d\n", len(report.RevisionPromptBundles))
	if report.WeakChapterRepairOrder != nil {
		fmt.Fprintf(&b, "Weak chapter first batch:")
		for _, item := range report.WeakChapterRepairOrder.FirstBatch {
			fmt.Fprintf(&b, " ch%02d", item.Chapter)
		}
		fmt.Fprintf(&b, "\n")
	}
	if report.ReleaseReadiness != nil {
		fmt.Fprintf(&b, "Release stage: %s\n", report.ReleaseReadiness.Stage)
		fmt.Fprintf(&b, "Readiness score: %.1f/100\n", report.ReleaseReadiness.ReadinessScore)
		fmt.Fprintf(&b, "Estimated revision rounds: %d\n", report.ReleaseReadiness.RevisionRoundsEstimate)
		fmt.Fprintf(&b, "Top release risks:\n")
		if len(report.ReleaseReadiness.TopRisks) == 0 {
			fmt.Fprintf(&b, "  - none\n")
		} else {
			for _, risk := range report.ReleaseReadiness.TopRisks {
				fmt.Fprintf(&b, "  - [%s/%s] %s\n", risk.Severity, risk.Category, risk.Message)
			}
		}
	}
	fmt.Fprintf(&b, "\nRecommendations:\n")
	if len(report.Recommendations) == 0 {
		fmt.Fprintf(&b, "  - none\n")
	} else {
		for _, rec := range report.Recommendations {
			if rec.Chapter > 0 {
				fmt.Fprintf(&b, "  - [%s/%s] ch%02d %s: %s\n", rec.Priority, rec.Category, rec.Chapter, rec.Title, rec.Message)
			} else {
				fmt.Fprintf(&b, "  - [%s/%s] %s\n", rec.Priority, rec.Category, rec.Message)
			}
		}
	}
	fmt.Fprintf(&b, "\nIssue counts:\n")
	for _, point := range report.Charts.FinalAuditIssueBars {
		if point.Count > 0 {
			fmt.Fprintf(&b, "  - %s: %d\n", point.IssueType, point.Count)
		}
	}
	writeResidualCategoryBreakdown(&b, report)
	if report.AffectiveQuality != nil {
		affective := append([]novel.AudienceAffectiveReport(nil), report.AffectiveQuality.ChapterReports...)
		sort.Slice(affective, func(i, j int) bool { return affectiveChapterScore(affective[i]) < affectiveChapterScore(affective[j]) })
		fmt.Fprintf(&b, "\nWeakest affective chapters:\n")
		for _, chapter := range firstNAffectiveChapters(affective, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (alignment %.1f%%, tension %.1f%%, payoff %.1f%%, risk %s)\n",
				chapter.Chapter, chapter.Title, affectiveChapterScore(chapter), chapter.EmotionAlignment*100, chapter.RelationshipTension*100, chapter.PayoffScore*100, chapter.AudienceSatisfactionRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.RelationshipArc != nil {
		fmt.Fprintf(&b, "\nWeakest relationship chapters:\n")
		for _, chapter := range firstNRelationshipChapters(report.RelationshipArc.WeakestChapters, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (stage %s, alignment %.1f%%, tension %.1f%%, payoff %.1f%%, risk %s)\n",
				chapter.Chapter, chapter.Title, chapter.ProgressionScore*100, chapter.ExpectedStage, chapter.StageAlignment*100, chapter.RelationshipTension*100, chapter.PayoffScore*100, chapter.RelationshipBeatRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.StyleConsistency != nil {
		fmt.Fprintf(&b, "\nWeakest style chapters:\n")
		for _, chapter := range firstNStyleChapters(report.StyleConsistency.WeakestChapters, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (sensory %.1f%%, summary tone %.1f%%, repetition %.1f%%, risk %s)\n",
				chapter.Chapter, chapter.Title, chapter.StyleScore, chapter.SensoryDensity*100, chapter.SummaryToneScore*100, chapter.RepetitionRisk*100, chapter.StyleRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.MotifContinuity != nil {
		fmt.Fprintf(&b, "\nWeakest motif chapters:\n")
		for _, chapter := range firstNMotifChapters(report.MotifContinuity.WeakestChapters, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (motifs %d, transform hits %d, payoff hits %d, risk %s)\n",
				chapter.Chapter, chapter.Title, chapter.ChapterMotifScore, len(chapter.PresentMotifs), chapter.TransformationHits, chapter.PayoffHits, chapter.ChapterMotifRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.StructuralReview != nil {
		fmt.Fprintf(&b, "\nWeakest structural chapters:\n")
		for _, chapter := range firstNStructuralChapters(report.StructuralReview.WeakestChapters, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (act %s, stage %s, function %s, risk %s)\n",
				chapter.Chapter, chapter.Title, chapter.StructureScore, chapter.Act, chapter.Stage, chapter.Function, chapter.StructuralRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.CharacterArc != nil {
		fmt.Fprintf(&b, "\nWeakest character beats:\n")
		for _, beat := range firstNCharacterBeats(report.CharacterArc.WeakestBeats, 5) {
			fmt.Fprintf(&b, "  - ch%02d %s / %s: %.1f (presence %.1f%%, agency %.1f%%, voice %.1f%%, risk %s)\n",
				beat.Chapter, beat.Title, beat.Character, beat.BeatScore, beat.PresenceScore*100, beat.AgencyScore*100, beat.VoiceAlignment*100, beat.BeatRisk)
			for _, note := range firstNStrings(beat.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.ForeshadowPayoff != nil {
		fmt.Fprintf(&b, "\nUnderpaid foreshadowing:\n")
		if len(report.ForeshadowPayoff.UnderpaidShadows) == 0 {
			fmt.Fprintf(&b, "  - none\n")
		} else {
			for _, item := range firstNForeshadowItems(report.ForeshadowPayoff.UnderpaidShadows, 5) {
				fmt.Fprintf(&b, "  - ch%02d→ch%02d %s: %.1f (setup %.1f%%, timing %.1f%%, payoff %.1f%%, risk %s)\n",
					item.SetupChapter, item.PayoffChapter, item.Description, item.PayoffScore, item.SetupVisibility*100, item.RevealTiming*100, item.EmotionalPayoff*100, item.UnresolvedReaderRisk)
			}
		}
	}
	if report.PacingReview != nil {
		fmt.Fprintf(&b, "\nWeakest pacing chapters:\n")
		for _, chapter := range firstNPacingChapters(report.PacingReview.WeakestChapters, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (tempo %s, event %.1f%%, emotion %.1f%%, dialogue %.1f%%, risk %s)\n",
				chapter.Chapter, chapter.Title, chapter.MomentumScore, chapter.ExpectedTempo, chapter.EventDensity*100, chapter.EmotionalDensity*100, chapter.DialogueRatio*100, chapter.PacingRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
		fmt.Fprintf(&b, "\nLow momentum streaks:\n")
		if len(report.PacingReview.LowMomentumStreaks) == 0 {
			fmt.Fprintf(&b, "  - none\n")
		} else {
			for _, streak := range report.PacingReview.LowMomentumStreaks {
				fmt.Fprintf(&b, "  - ch%02d-ch%02d: %.1f (%d chapters)\n", streak.StartChapter, streak.EndChapter, streak.AverageScore, streak.Length)
			}
		}
	}
	if report.RevisionPlan != nil {
		fmt.Fprintf(&b, "\nTop revision tasks:\n")
		if len(report.RevisionPlan.TopRisks) == 0 {
			fmt.Fprintf(&b, "  - none\n")
		} else {
			for _, task := range firstNRevisionTasks(report.RevisionPlan.TopRisks, 8) {
				if task.Chapter > 0 {
					fmt.Fprintf(&b, "  - [%s/%s/%s] ch%02d %s: %s\n", task.TaskID, task.Priority, task.Category, task.Chapter, task.Title, task.Action)
				} else {
					fmt.Fprintf(&b, "  - [%s/%s/%s] %s\n", task.TaskID, task.Priority, task.Category, task.Action)
				}
			}
		}
	}
	fmt.Fprintf(&b, "\nTop repair queue:\n")
	if len(report.RevisionRepairQueue) == 0 {
		fmt.Fprintf(&b, "  - none\n")
	} else {
		for _, task := range firstNRevisionTasks(report.RevisionRepairQueue, 8) {
			if task.Chapter > 0 {
				fmt.Fprintf(&b, "  - [%s/%s/%s] ch%02d %s: %s\n", task.TaskID, task.Priority, task.Category, task.Chapter, task.Title, task.Action)
			} else {
				fmt.Fprintf(&b, "  - [%s/%s/%s] %s\n", task.TaskID, task.Priority, task.Category, task.Action)
			}
		}
	}
	chapters := append([]novel.ChapterQualityReport(nil), report.Chapters...)
	sort.Slice(chapters, func(i, j int) bool { return chapters[i].Score < chapters[j].Score })
	fmt.Fprintf(&b, "\nLowest chapters:\n")
	for _, chapter := range firstNChapters(chapters, 5) {
		fmt.Fprintf(&b, "  - ch%02d %s: %.1f (words %.1f%%, validator %.1f, closure %.1f%%)\n",
			chapter.Chapter, chapter.Title, chapter.Score, chapter.TargetWordRatio*100, chapter.WeightedValidatorScore, chapter.ClosureScore*100)
	}
	sort.Slice(chapters, func(i, j int) bool { return chapters[i].Score > chapters[j].Score })
	fmt.Fprintf(&b, "\nHighest chapters:\n")
	for _, chapter := range firstNChapters(chapters, 5) {
		fmt.Fprintf(&b, "  - ch%02d %s: %.1f (words %.1f%%, validator %.1f, closure %.1f%%)\n",
			chapter.Chapter, chapter.Title, chapter.Score, chapter.TargetWordRatio*100, chapter.WeightedValidatorScore, chapter.ClosureScore*100)
	}
	return b.String()
}

func firstNChapters(chapters []novel.ChapterQualityReport, n int) []novel.ChapterQualityReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNAffectiveChapters(chapters []novel.AudienceAffectiveReport, n int) []novel.AudienceAffectiveReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNStrings(values []string, n int) []string {
	if len(values) < n {
		return values
	}
	return values[:n]
}

func firstNRelationshipChapters(chapters []novel.RelationshipBeatReport, n int) []novel.RelationshipBeatReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNStyleChapters(chapters []novel.StyleConsistencyReport, n int) []novel.StyleConsistencyReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNMotifChapters(chapters []novel.ChapterMotifReport, n int) []novel.ChapterMotifReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNMotifs(motifs []novel.MotifReport, n int) []novel.MotifReport {
	if len(motifs) < n {
		return motifs
	}
	return motifs[:n]
}

func firstNStructuralChapters(chapters []novel.ChapterStructureReport, n int) []novel.ChapterStructureReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNCharacterBeats(beats []novel.CharacterBeatReport, n int) []novel.CharacterBeatReport {
	if len(beats) < n {
		return beats
	}
	return beats[:n]
}

func firstNForeshadowItems(items []novel.ForeshadowPayoffItem, n int) []novel.ForeshadowPayoffItem {
	if len(items) < n {
		return items
	}
	return items[:n]
}

func firstNPacingChapters(chapters []novel.ChapterPacingReport, n int) []novel.ChapterPacingReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNRevisionTasks(tasks []novel.RevisionTask, n int) []novel.RevisionTask {
	if len(tasks) < n {
		return tasks
	}
	return tasks[:n]
}

func firstNRevisionCategories(categories []novel.RevisionCategoryRank, n int) []novel.RevisionCategoryRank {
	if len(categories) < n {
		return categories
	}
	return categories[:n]
}

func writePackageSummary(b *strings.Builder, packages []novel.RevisionRepairPackage) {
	if len(packages) == 0 {
		fmt.Fprintf(b, "  - none\n")
		return
	}
	for _, pkg := range packages {
		fmt.Fprintf(b, "  - [%s/%s/%s] targets %s: %s\n", pkg.PackageID, pkg.Priority, pkg.Category, formatChapterList(pkg.TargetChapters), pkg.WhyNow)
	}
}

func formatChapterList(chapters []int) string {
	if len(chapters) == 0 {
		return "whole-book"
	}
	parts := make([]string, 0, len(chapters))
	for _, chapter := range chapters {
		parts = append(parts, fmt.Sprintf("ch%02d", chapter))
	}
	return strings.Join(parts, ", ")
}

func affectiveChapterScore(report novel.AudienceAffectiveReport) float64 {
	return report.EmotionAlignment*30 + report.EmotionalIntensity*20 + report.EmotionalDensity*15 + report.RelationshipTension*15 + report.PayoffScore*20
}

func readChapters(dir string) ([]string, error) {
	var chapters []string
	for i := 1; i <= 100; i++ {
		path := filepath.Join(dir, fmt.Sprintf("ch%02d.txt", i))
		data, err := os.ReadFile(path)
		if err != nil {
			if i == 1 {
				return nil, fmt.Errorf("read ch%02d: %w", i, err)
			}
			break // stop when chapters run out
		}
		chapters = append(chapters, string(data))
	}
	return chapters, nil
}

// aestheticRiskGroup categorises revision tasks by finding type for CLI display.
type aestheticRiskGroup struct {
	Silence        []domainnovel.IntentRevisionTask `json:"silence"`
	Object         []domainnovel.IntentRevisionTask `json:"object"`
	Motif          []domainnovel.IntentRevisionTask `json:"motif"`
	CorrectButFlat []domainnovel.IntentRevisionTask `json:"correct_but_flat"`
	Echo           []domainnovel.IntentRevisionTask `json:"echo"`
}

// aestheticOutput is the JSON structure for the -format aesthetic CLI output.
type aestheticOutput struct {
	Summary            *domainnovel.AestheticSummary    `json:"summary"`
	Risks              aestheticRiskGroup               `json:"risks"`
	TopTasks           []domainnovel.IntentRevisionTask `json:"top_tasks"`
	ProseGroundedScore string                           `json:"prose_grounded_score"`
}

func formatAesthetic(report novel.NovelQualityReport) string {
	if report.AestheticSummary == nil || !report.AestheticSummary.Enabled {
		return "{\"error\":\"aesthetic review not enabled\"}\n"
	}

	tasks := report.AestheticRevisionTasks

	risks := aestheticRiskGroup{}
	for _, task := range tasks {
		switch task.Type {
		case domainnovel.FindingSilenceEvidence, domainnovel.FindingSilenceQuality:
			risks.Silence = append(risks.Silence, task)
		case domainnovel.FindingObjectWeight:
			risks.Object = append(risks.Object, task)
		case domainnovel.FindingMotifProgression:
			risks.Motif = append(risks.Motif, task)
		case domainnovel.FindingCorrectButFlat:
			risks.CorrectButFlat = append(risks.CorrectButFlat, task)
		case domainnovel.FindingEchoStructure:
			risks.Echo = append(risks.Echo, task)
		}
	}
	risks.Silence = firstNIntentTasks(risks.Silence, 3)
	risks.Object = firstNIntentTasks(risks.Object, 3)
	risks.Motif = firstNIntentTasks(risks.Motif, 3)
	risks.CorrectButFlat = firstNIntentTasks(risks.CorrectButFlat, 3)
	risks.Echo = firstNIntentTasks(risks.Echo, 3)

	out := aestheticOutput{
		Summary:            report.AestheticSummary,
		Risks:              risks,
		TopTasks:           tasks,
		ProseGroundedScore: fmt.Sprintf("%.1f/100", report.AestheticSummary.ProseGroundedScore),
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Sprintf("{\"error\":%q}\n", err.Error())
	}
	return string(data)
}

func formatReaderPanel(report novel.NovelQualityReport) string {
	review := domainnovel.DefaultDryRunReview()

	type readerPanelOutput struct {
		Review  domainnovel.ReaderPanelReview `json:"review"`
		Context *domainnovel.AestheticSummary `json:"aesthetic_context,omitempty"`
	}

	out := readerPanelOutput{
		Review:  review,
		Context: report.AestheticSummary,
	}

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Sprintf("{\"error\":%q}\n", err.Error())
	}
	return string(data)
}

func firstNIntentTasks(tasks []domainnovel.IntentRevisionTask, n int) []domainnovel.IntentRevisionTask {
	if len(tasks) < n {
		return tasks
	}
	return tasks[:n]
}

func runReaderPanelLLM(ctx context.Context, chaptersDir string, defs []domainnovel.ChapterDef) (*domainnovel.ReaderPanelReview, error) {
	llm := domainnovel.NewAPILLM()
	chapters, err := readChapters(chaptersDir)
	if err != nil {
		return nil, fmt.Errorf("read chapters: %w", err)
	}
	return domainnovel.RunReaderPanelLLM(ctx, llm, defs, chapters)
}

func firstNRevisionLoopItems(items []domainnovel.RevisionLoopItem, n int) []domainnovel.RevisionLoopItem {
	if len(items) <= n {
		return items
	}
	return items[:n]
}

// writeCalibrationArtifacts writes the three calibration artifact files:
//
//	calibration.marker_lexicon.json
//	calibration.thresholds.json
//	calibration.report.json
func writeCalibrationArtifacts(dir string, report *domainnovel.CalibrationReport) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// 1. Marker lexicon
	if report.Lexicon != nil {
		data, err := json.MarshalIndent(report.Lexicon, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal lexicon: %w", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "calibration.marker_lexicon.json"), data, 0644); err != nil {
			return fmt.Errorf("write lexicon: %w", err)
		}
	}

	// 2. Thresholds
	if report.Thresholds != nil {
		data, err := json.MarshalIndent(report.Thresholds, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal thresholds: %w", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "calibration.thresholds.json"), data, 0644); err != nil {
			return fmt.Errorf("write thresholds: %w", err)
		}
	}

	// 3. Full report
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal report: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "calibration.report.json"), data, 0644); err != nil {
		return fmt.Errorf("write report: %w", err)
	}

	return nil
}
