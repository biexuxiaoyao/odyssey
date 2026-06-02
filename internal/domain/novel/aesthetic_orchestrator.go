package noveldomain

import (
	"fmt"
	"strings"
)

// AestheticReviewOrchestrator coordinates all P5 evaluators for a given scope.
type AestheticReviewOrchestrator struct {
	contract      *TextIntentContract
	silenceEval   *SilenceQualityEvaluator
	objectEval    *ObjectWeightEvaluator
	motifEval     *MotifProgressionEvaluator
	deltaDetector *AestheticDeltaDetector
	taskBuilder   *IntentRevisionTaskBuilder
	ironyEval     *DramaticIronyEvaluator
	textureEval   *TextureQualityEvaluator
}

// NewAestheticReviewOrchestrator creates a fully wired orchestrator.
func NewAestheticReviewOrchestrator(contract *TextIntentContract) *AestheticReviewOrchestrator {
	if contract == nil {
		contract = DefaultNovelContract()
	}
	return &AestheticReviewOrchestrator{
		contract:      contract,
		silenceEval:   NewSilenceQualityEvaluator(contract),
		objectEval:    NewObjectWeightEvaluator(contract),
		motifEval:     NewMotifProgressionEvaluator(contract),
		deltaDetector: NewAestheticDeltaDetector(contract),
		taskBuilder:   NewIntentRevisionTaskBuilder(contract),
		ironyEval:     NewDramaticIronyEvaluator(contract),
			textureEval:   NewTextureQualityEvaluator(contract),
	}
}

// ReviewChapter runs all evaluators for a single chapter.
func (o *AestheticReviewOrchestrator) ReviewChapter(evidence StructuredEvidence) IntentReview {
	// Run silence evaluation
	silenceInput := SilenceInput{
		ChapterID:            evidence.ChapterID,
		SceneEvents:          evidence.SceneEvents,
		CharacterConstraints: evidence.CharacterConstraints,
		KnowledgeStateRefs:   evidence.KnowledgeStateRefs,
		BeatType:             evidence.BeatType,
		MonoNoAware:          evidence.MonoNoAware,
		RetreatIndex:         evidence.RetreatIndex,
	}
	silenceResult := o.silenceEval.Evaluate(silenceInput)

	// Run object evaluation
	objectInput := ObjectInput{
		ChapterID:  evidence.ChapterID,
		ObjectRefs: evidence.ObjectRefs,
	}
	objectResult := o.objectEval.Evaluate(objectInput)

	// Run motif evaluation (chapter scope — capped at Level 3)
	chNum := 0
	fmt.Sscanf(evidence.ChapterID, "ch%02d", &chNum)
	motifInput := MotifInput{
		ChapterID:     evidence.ChapterID,
		ChapterNum:    chNum,
		MotifMentions: evidence.MotifMentions,
	}
	motifResult := o.motifEval.Evaluate(motifInput)

	// Run delta detection
	// For chapter-level review, we assume structure/causality can be determined
	// from evidence presence. If scene events exist and character constraints are respected,
	// we consider structure+causality as passed.
	structPassed := len(evidence.SceneEvents) > 0
	causalityPassed := hasCausalLinks(evidence)
	deltaInput := DeltaInput{
		ChapterID:            evidence.ChapterID,
		StructurePassed:      structPassed,
		CausalityPassed:      causalityPassed,
		SilenceResults:       []SilenceResult{silenceResult},
		ObjectResults:        objectResult.Results,
		MotifResults:         motifResult.Results,
		RelationshipDeltas:   evidence.RelationshipDeltas,
		CharacterConstraints: evidence.CharacterConstraints,
		ProseSignals:         evidence.ProseSignals,
	}
		deltaResult := o.deltaDetector.Evaluate(deltaInput)

	// Collect all findings
	findings := make([]IntentFinding, 0)
	strengths := make([]IntentStrength, 0)
	debts := make([]IntentDebt, 0)
	// Run texture evaluation
		textureInput := TextureInput{
			ChapterID:  evidence.ChapterID,
			ChapterNum: chNum,
			ProseText:  evidence.ProseFullText,
		}
		textureResult := o.textureEval.Evaluate(textureInput)

		for _, tf := range textureResult.Findings {
			findings = append(findings, tf)
		}


	if silenceResult.Finding != nil {
		if silenceResult.AutoRepairAllowed {
			findings = append(findings, *silenceResult.Finding)
		} else {
			// Good silence → strength
			strengths = append(strengths, IntentStrength{
				Type:     FindingSilenceQuality,
				Chapter:  evidence.ChapterID,
				Strength: fmt.Sprintf("好沉默: %s", silenceResult.Class),
			})
		}
	}

	for _, objRes := range objectResult.Results {
		if objRes.Finding != nil {
			findings = append(findings, *objRes.Finding)
			debts = append(debts, IntentDebt{
				Type:    FindingObjectWeight,
				Chapter: evidence.ChapterID,
				Debt:    objRes.Finding.Message,
				Risk:    objRes.FuturePayoffRisk,
			})
		}
	}

	for _, motifRes := range motifResult.Results {
		if motifRes.Finding != nil {
			findings = append(findings, *motifRes.Finding)
		}
	}

	if deltaResult.Finding != nil {
		findings = append(findings, *deltaResult.Finding)
	}

	return IntentReview{
		Scope:     "chapter",
		ChapterID: evidence.ChapterID,
		Findings:  findings,
		Strengths: strengths,
		Debts:     debts,
		Deltas:    deltaResult.Deltas,
	}
}

// collectEvidenceRefs collects all SourceRefs from structured evidence.
func collectEvidenceRefs(evidence StructuredEvidence) []SourceRef {
	refs := make([]SourceRef, 0)
	for _, e := range evidence.SceneEvents {
		refs = append(refs, e.Ref)
	}
	for _, m := range evidence.MotifMentions {
		refs = append(refs, m.Ref)
	}
	for _, o := range evidence.ObjectRefs {
		refs = append(refs, o.Ref)
	}
	for _, r := range evidence.RelationshipDeltas {
		refs = append(refs, r.Ref)
	}
	for _, c := range evidence.CharacterConstraints {
		refs = append(refs, c.Ref)
	}
	for _, k := range evidence.KnowledgeStateRefs {
		refs = append(refs, k.Ref)
	}
	for _, p := range evidence.ProseEvidence {
		refs = append(refs, p.Ref)
	}
	for _, r := range evidence.ProseSignals.Refs {
		refs = append(refs, r)
	}
	return refs
}

// evidenceRefsFromReview extracts all SourceRefs from a review's findings.
func evidenceRefsFromReview(review IntentReview) []SourceRef {
	seen := make(map[string]bool)
	refs := make([]SourceRef, 0)
	for _, f := range review.Findings {
		for _, ref := range f.EvidenceRefs {
			if !seen[ref.ID] {
				seen[ref.ID] = true
				refs = append(refs, ref)
			}
		}
	}
	return refs
}

func hasCausalLinks(evidence StructuredEvidence) bool {
	return len(evidence.SceneEvents) > 0 && len(evidence.CharacterConstraints) > 0
}

// ReviewBook runs all evaluators at book level (allows Level 4-5 motifs).
func (o *AestheticReviewOrchestrator) ReviewBook(allEvidence []StructuredEvidence) IntentReview {
	allFindings := make([]IntentFinding, 0)
	allStrengths := make([]IntentStrength, 0)
	allDebts := make([]IntentDebt, 0)
	allDeltas := make([]AestheticDelta, 0)
	allRefs := make([]SourceRef, 0)

	// Run chapter-level reviews
	for _, evidence := range allEvidence {
		chapterReview := o.ReviewChapter(evidence)
		allFindings = append(allFindings, chapterReview.Findings...)
		allStrengths = append(allStrengths, chapterReview.Strengths...)
		allDebts = append(allDebts, chapterReview.Debts...)
		allDeltas = append(allDeltas, chapterReview.Deltas...)
		for _, ref := range evidenceRefsFromReview(chapterReview) {
			allRefs = append(allRefs, ref)
		}
	}

	// Run book-level motif evaluation (no level cap)
	if len(allEvidence) > 0 {
		bookMotifMentions := make([]MotifMention, 0)
		for _, evidence := range allEvidence {
			bookMotifMentions = append(bookMotifMentions, evidence.MotifMentions...)
		}
		bookMotifInput := MotifInput{
			ChapterID:     "book",
			MotifMentions: bookMotifMentions,
			IsBookReview:  true,
		}
		bookMotifResult := o.motifEval.Evaluate(bookMotifInput)
		for _, mr := range bookMotifResult.Results {
			if mr.Finding != nil {
				allFindings = append(allFindings, *mr.Finding)
			}
			if mr.CurrentLevel >= MotifLevelMemoryTrigger {
				allStrengths = append(allStrengths, IntentStrength{
					Type:     FindingMotifProgression,
					Chapter:  "book",
					Strength: fmt.Sprintf("母题 %s 达到 Level %d: %s", mr.MotifName, mr.CurrentLevel, motifLevelDescription(mr.CurrentLevel)),
				})
			}
		}
	}

	// P3-03 calibration: book-level object lifecycle completion check
	if o.contract != nil {
		for _, objDef := range o.contract.DomainProfile.AestheticObjects {
			lifecycle := objDef.ExpectedLifecycle
			if len(lifecycle) == 0 {
				continue
			}
			finalStage := lifecycle[len(lifecycle)-1]
			reachedFinal := false
			for _, evidence := range allEvidence {
				for _, ref := range evidence.ObjectRefs {
					if (ref.Object == objDef.ID || ref.Object == objDef.Name) && ref.Stage == finalStage {
						reachedFinal = true
						break
					}
				}
				if reachedFinal {
					break
				}
			}
			if reachedFinal {
				allStrengths = append(allStrengths, IntentStrength{
					Type:     FindingObjectWeight,
					Chapter:  "book",
					Strength: fmt.Sprintf("%s 完成了完整生命周期（%s）", objDef.Name, strings.Join(lifecycle, " → ")),
				})
			}
		}
	}

	return IntentReview{
		Scope:     "book",
		Findings:  allFindings,
		Strengths: allStrengths,
		Debts:     allDebts,
		Deltas:    allDeltas,
	}
}

// BuildSummaryFromReviews builds an AestheticSummary from all reviews and tasks.
func (o *AestheticReviewOrchestrator) BuildSummaryFromReviews(reviews []IntentReview, tasks []IntentRevisionTask) AestheticSummary {
	return o.BuildSummaryFromReviewsWithProseScore(reviews, tasks, 0)
}

// BuildSummaryFromReviewsWithProseScore builds an AestheticSummary and blends the
// chapter-definition driven P5 score with prose-grounded evidence.
func (o *AestheticReviewOrchestrator) BuildSummaryFromReviewsWithProseScore(reviews []IntentReview, tasks []IntentRevisionTask, proseGroundedScore float64) AestheticSummary {
	strengths := make([]IntentStrength, 0)
	debts := make([]IntentDebt, 0)
	highCount := 0
	mediumCount := 0

	for _, review := range reviews {
		strengths = append(strengths, review.Strengths...)
		debts = append(debts, review.Debts...)
		for _, f := range review.Findings {
			switch f.Severity {
			case SeverityHigh:
				highCount++
			case SeverityMedium:
				mediumCount++
			}
		}
	}

	riskLevel := "low"
	if highCount > 0 {
		riskLevel = "high"
	} else if mediumCount > 0 {
		riskLevel = "medium"
	}

	// Deduplicate strengths and debts
	strengths = dedupeStrengths(strengths)
	debts = dedupeDebts(debts)

	// Top strengths (max 8)
	if len(strengths) > 8 {
		strengths = strengths[:8]
	}

	// Top debts (max 5)
	if len(debts) > 5 {
		debts = debts[:5]
	}

	chapterDefScore := chapterDefAestheticScore(riskLevel, len(strengths), len(debts), len(tasks))
	proseGroundedScore = clampScore(proseGroundedScore)
	aestheticScore := clampScore(chapterDefScore*0.5 + proseGroundedScore*0.5)

	return AestheticSummary{
		Enabled:            true,
		SoftRiskLevel:      riskLevel,
		AestheticScore:     round2(aestheticScore),
		ProseGroundedScore: round2(proseGroundedScore),
		TopStrengths:       strengths,
		TopDebts:           debts,
		RevisionTaskCount:  len(tasks),
	}
}

func chapterDefAestheticScore(riskLevel string, strengthCount, debtCount, taskCount int) float64 {
	score := 100.0
	switch riskLevel {
	case "high":
		score = 45
	case "medium":
		score = 70
	case "low":
		score = 88
	}
	score += float64(strengthCount) * 2
	score -= float64(debtCount) * 3
	score -= float64(taskCount) * 1.5
	return clampScore(score)
}

func dedupeStrengths(items []IntentStrength) []IntentStrength {
	seen := make(map[string]bool)
	result := make([]IntentStrength, 0)
	for _, item := range items {
		key := string(item.Type) + "/" + item.Chapter
		if !seen[key] {
			seen[key] = true
			result = append(result, item)
		}
	}
	return result
}

func dedupeDebts(items []IntentDebt) []IntentDebt {
	seen := make(map[string]bool)
	result := make([]IntentDebt, 0)
	for _, item := range items {
		key := string(item.Type) + "/" + item.Chapter + "/" + item.Debt
		if !seen[key] {
			seen[key] = true
			result = append(result, item)
		}
	}
	return result
}

// BuildAestheticArtifactBundle assembles the complete P5 artifact bundle.
func (o *AestheticReviewOrchestrator) BuildAestheticArtifactBundle(
	contract *TextIntentContract,
	reviews []IntentReview,
	tasks []IntentRevisionTask,
	allRefs []SourceRef,
) *AestheticArtifactBundle {
	return &AestheticArtifactBundle{
		Contract:      contract,
		Reviews:       reviews,
		RevisionTasks: tasks,
		EvidenceRefs:  allRefs,
	}
}

// runAestheticReview is called from EvaluateNovelQuality to produce the P5 summary.
// It constructs StructuredEvidence from existing pipeline data (chapter definitions,
// plot threads, character states, objects, scent levels) and feeds it to the
// deterministic P5 evaluators for non-empty findings.
func (p *Plugin) runAestheticReview() (*AestheticSummary, []IntentRevisionTask) {
	orchestrator := NewAestheticReviewOrchestrator(DefaultNovelContract())

	// Build structured evidence from existing chapter definitions.
	// Each ChapterDef is a rich source of deterministic evidence:
	//   - PlotThreads    → SceneEvents
	//   - Characters     → CharacterConstraints + KnowledgeStateRefs
	//   - Objects        → ObjectRefs
	//   - ScentLevel     → MotifMentions
	allEvidence := make([]StructuredEvidence, 0, len(p.chapters))
	proseExtractor := NewProseEvidenceExtractor()
	retreatCount := 0
	for i := range p.chapters {
		chID := fmt.Sprintf("ch%02d", i+1)
		evidence := StructuredEvidence{ChapterID: chID}
		evidence.ProseFullText = p.chapters[i]

		if len(p.chaptersDef) > 0 && i < len(p.chaptersDef) {
			def := p.chaptersDef[i]

			// 1) SceneEvents from PlotThreads (status → event type)
			for _, pt := range def.PlotThreads {
				evidence.SceneEvents = append(evidence.SceneEvents, SceneEvent{
					Ref: SourceRef{
						Kind: "plot_thread", ID: chID + "." + pt.Title, ChapterID: chID,
						Source: "chapter_def", Display: pt.Title + ": " + pt.Status,
					},
					Type:   "thread_" + pt.Status,
					Actor:  def.POV,
					Target: pt.Title,
				})
			}

			// 2) CharacterConstraints from each character's state description
			for _, ch := range def.Characters {
				evidence.CharacterConstraints = append(evidence.CharacterConstraints, CharacterConstraintInfo{
					Character:  ch.Name,
					Constraint: ch.State,
					Respected:  true,
					Ref: SourceRef{
						Kind: "character", ID: chID + "." + ch.Name, ChapterID: chID,
						Source: "chapter_def", Display: ch.Name + ": " + ch.State,
					},
				})
			}

			// 3) ObjectRefs from Objects (lifecycle stage inferred from FirstApp/LastApp and contract lifecycle)
			for _, obj := range def.Objects {
				stage := stageForObject(obj, orchestrator.contract.DomainProfile.AestheticObjects)
				evidence.ObjectRefs = append(evidence.ObjectRefs, ObjectRef{
					Ref: SourceRef{
						Kind: "object", ID: chID + "." + obj.Name, ChapterID: chID,
						Source: "chapter_def", Display: obj.Name + " (" + stage + ")",
					},
					Object:  obj.Name,
					Stage:   stage,
					Context: obj.Note,
				})
			}

			// 4) MotifMentions from ScentLevel (threshold → motif level)
			if def.ScentLevel > 0 {
				level := 1
				switch {
				case def.ScentLevel >= 0.8:
					level = 5 // fate_symbol
				case def.ScentLevel >= 0.6:
					level = 3 // relationship_mechanism
				case def.ScentLevel >= 0.3:
					level = 2 // body_fact
				}
				evidence.MotifMentions = append(evidence.MotifMentions, MotifMention{
					Ref: SourceRef{
						Kind: "scent", ID: chID + ".scent", ChapterID: chID,
						Source:  "chapter_def",
						Display: fmt.Sprintf("scent_level=%.1f", def.ScentLevel),
					},
					Motif:  "medicine_smell",
					Level:  level,
					Effect: def.MonoNoAware,
				})
			}

			// 5) KnowledgeStateRefs from POV character knowledge
			for _, ch := range def.Characters {
				if ch.POV {
					evidence.KnowledgeStateRefs = append(evidence.KnowledgeStateRefs, KnowledgeStateRef{
						Character: ch.Name,
						Knowledge: ch.State,
						Ref: SourceRef{
							Kind: "knowledge", ID: chID + ".pov." + ch.Name, ChapterID: chID,
							Source: "chapter_def", Display: ch.Name + " POV: " + ch.State,
						},
					})
				}
			}
			// P3-03 calibration: pass narrative context for poetic silence detection
			evidence.BeatType = def.BeatType
			evidence.MonoNoAware = def.MonoNoAware

			// P3-03 calibration: track retreat sequence across chapters
			if strings.Contains(def.BeatType, "retreat") {
				retreatCount++
				evidence.RetreatIndex = retreatCount
			}
		}

		proseEvidence := proseExtractor.Extract(chID, p.chapters[i])
		mergeProseEvidence(&evidence, proseEvidence)
		evidence.ProseGroundedScore = round2(computeProseGroundedScore(&evidence))

		allEvidence = append(allEvidence, evidence)
	}

	// Short-circuit when no structured evidence is available
	hasEvidence := false
	for _, ev := range allEvidence {
		if len(ev.SceneEvents) > 0 || len(ev.ObjectRefs) > 0 || len(ev.MotifMentions) > 0 ||
			len(ev.RelationshipDeltas) > 0 || len(ev.CharacterConstraints) > 0 || len(ev.KnowledgeStateRefs) > 0 {
			hasEvidence = true
			break
		}
	}
	if !hasEvidence {
		p.aestheticArtifactBundle = nil // clear stale bundle from prior run
		summary := AestheticSummary{Enabled: true, SoftRiskLevel: "low", AestheticScore: 70, ProseGroundedScore: 0}
		return &summary, []IntentRevisionTask{}
	}

	reviews := make([]IntentReview, 0)
	for _, evidence := range allEvidence {
		review := orchestrator.ReviewChapter(evidence)
		reviews = append(reviews, review)
	}

	// Collect all findings from chapter reviews
	allFindings := make([]IntentFinding, 0)
	for _, review := range reviews {
		allFindings = append(allFindings, review.Findings...)
	}

	// P3-05: Book-level echo structure evaluation
	if len(p.chapters) > 0 {
		echoEval := NewEchoReviewEvaluator(orchestrator.contract)
		chTexts := make(map[int]string)
		for i, text := range p.chapters {
			chTexts[i+1] = text
		}
		echoInput := EchoReviewInput{ChapterTexts: chTexts}
		echoResult := echoEval.Evaluate(echoInput)

		if len(echoResult.Findings) > 0 {
			allFindings = append(allFindings, echoResult.Findings...)
		}

		// Add echo strengths to the book-level review
		if len(echoResult.Strengths) > 0 {
			bookReview := IntentReview{
				Scope:     "book",
				ChapterID: "book",
				Strengths: echoResult.Strengths,
			}
			reviews = append(reviews, bookReview)
		}
		_ = echoResult // reserved for additional book-level review integration
	}

	// P3-03: Book-level dramatic irony evaluation
	ironyInput := DramaticIronyInput{AllEvidence: allEvidence}
	ironyResult := orchestrator.ironyEval.Evaluate(ironyInput)
	if ironyResult.Finding != nil {
		allFindings = append(allFindings, *ironyResult.Finding)
	}
	for _, s := range ironyResult.Strengths {
		strengthReview := IntentReview{
			Scope:     "book",
			ChapterID: "book",
			Strengths: []IntentStrength{s},
		}
		reviews = append(reviews, strengthReview)
	}

	// P2-1: Detect mechanism-present-but-no-payoff failures.
	// When aesthetic mechanisms (echo, irony, silence, object, motif) are detected
	// but the prose-grounded emotional payoff score is low, the problem is not
	// "add more echoes" but "why didn't the mechanism land emotionally."
	proseGroundedScore := averageProseGroundedScore(allEvidence)
	allFindings = detectMechanismFailures(orchestrator, allFindings, allEvidence, proseGroundedScore)

	// Build and sort revision tasks
	tasks := orchestrator.taskBuilder.BuildTasks(allFindings)
	SortTasks(tasks)

	// Build summary
	summary := orchestrator.BuildSummaryFromReviewsWithProseScore(reviews, tasks, proseGroundedScore)

	// Build and stash the full artifact bundle for persistence by caller.
	allRefs := make([]SourceRef, 0)
	for _, ev := range allEvidence {
		allRefs = append(allRefs, collectEvidenceRefs(ev)...)
	}
	p.aestheticArtifactBundle = orchestrator.BuildAestheticArtifactBundle(
		orchestrator.contract, reviews, tasks, allRefs,
	)

	return &summary, tasks
}

// detectMechanismFailures checks whether aesthetic mechanisms are present but
// failed to produce emotional payoff, and whether structural signals are strong
// while emotion density is low. It appends findings of type
// FindingMechanismNoPayoff and FindingEmotionNotCashedOut when triggered.
func detectMechanismFailures(
	o *AestheticReviewOrchestrator,
	allFindings []IntentFinding,
	allEvidence []StructuredEvidence,
	proseGroundedScore float64,
) []IntentFinding {
	result := make([]IntentFinding, 0, len(allFindings))
	result = append(result, allFindings...)

	if len(allEvidence) == 0 {
		return result
	}

	// Count mechanisms that are active (present in findings or evidence)
	hasEchoMechanism := false
	hasIronyMechanism := false
	hasSilenceMechanism := false
	hasObjectMechanism := false
	hasMotifStrong := false

	for _, f := range allFindings {
		switch f.Type {
		case FindingEchoStructure:
			hasEchoMechanism = true
		case FindingDramaticIrony:
			hasIronyMechanism = true
		case FindingSilenceQuality, FindingSilenceEvidence:
			hasSilenceMechanism = true
		case FindingObjectWeight:
			hasObjectMechanism = true
		case FindingMotifProgression:
			// Motif findings are only produced when progression is below threshold;
			// check evidence directly for strong motif signal
		}
	}

	// Check for strong motif signal in evidence (Level >= 3)
	for _, ev := range allEvidence {
		for _, m := range ev.MotifMentions {
			if m.Level >= 3 {
				hasMotifStrong = true
				break
			}
		}
		if hasMotifStrong {
			break
		}
	}

	mechanismCount := 0
	if hasEchoMechanism {
		mechanismCount++
	}
	if hasIronyMechanism {
		mechanismCount++
	}
	if hasSilenceMechanism {
		mechanismCount++
	}
	if hasObjectMechanism {
		mechanismCount++
	}

	// ── Finding: mechanism_present_but_no_payoff (score 3-6) ──
	// Triggered when aesthetic mechanisms are active but prose-grounded
	// emotional score is below threshold (the mechanisms didn't land).
	if mechanismCount >= 1 && proseGroundedScore < 60 {
		severity := SeverityMedium // score ~5
		confidence := 0.65 + float64(mechanismCount)*0.05
		if confidence > 0.9 {
			confidence = 0.9
		}
		if proseGroundedScore < 30 {
			severity = SeverityHigh // score ~3, severe failure
		}

		mechanismNames := []string{}
		if hasEchoMechanism {
			mechanismNames = append(mechanismNames, "回响结构")
		}
		if hasIronyMechanism {
			mechanismNames = append(mechanismNames, "戏剧性反讽")
		}
		if hasSilenceMechanism {
			mechanismNames = append(mechanismNames, "沉默")
		}
		if hasObjectMechanism {
			mechanismNames = append(mechanismNames, "物件")
		}

		result = append(result, IntentFinding{
			Type:              FindingMechanismNoPayoff,
			ChapterID:         "book",
			Severity:          severity,
			Confidence:        round2(confidence),
			AutoRepairAllowed: true,
			Message: fmt.Sprintf(
				"审美机制存在但情绪回报不足: %s 机制已部署，但散文落地分仅 %.0f/100。"+
					"问题不是'继续添加机制'，而是'为什么已有机制没有打中读者'。"+
					"请检查情绪兑现的具体位置，而非继续叠加回响次数。",
				strings.Join(mechanismNames, "、"), proseGroundedScore,
			),
		})
	}

	// ── Finding: emotion_not_cashed_out (score 1-3) ──
	// Triggered when structural signals are strong (motif Level >= 3, or
	// high structural reviews) but emotional density is critically low.
	if hasMotifStrong && proseGroundedScore < 40 {
		result = append(result, IntentFinding{
			Type:              FindingEmotionNotCashedOut,
			ChapterID:         "book",
			Severity:          SeverityHigh, // score ~2
			Confidence:        0.75,
			AutoRepairAllowed: true,
			Message: fmt.Sprintf(
				"结构性信号强但情绪未兑现: 母题已推进到关系机制/记忆触发层面，"+
					"但散文情绪落地分仅 %.0f/100（< 40%%）。"+
					"框架好但不动人——需要将结构性的母题推进转化为具体的情绪时刻。"+
					"建议: 在母题出现的章节加入身体记忆/沉默/回头等情绪兑现动作。",
				proseGroundedScore,
			),
		})
	}

	return result
}

// stageForObject determines the correct lifecycle stage for a chapter object
// by consulting the contract's ExpectedLifecycle. Falls back to the hardcoded
// defaults when no contract match is found.
func averageProseGroundedScore(evidence []StructuredEvidence) float64 {
	if len(evidence) == 0 {
		return 0
	}
	var total float64
	for i := range evidence {
		total += evidence[i].ProseGroundedScore
	}
	return round2(total / float64(len(evidence)))
}

func stageForObject(obj ChapterObj, defs []AestheticObjectDef) string {
	if obj.FirstApp {
		return "life_object"
	}
	for _, d := range defs {
		if d.Name == obj.Name || d.ID == obj.Name {
			if obj.LastApp && len(d.ExpectedLifecycle) > 0 {
				return d.ExpectedLifecycle[len(d.ExpectedLifecycle)-1]
			}
			if len(d.ExpectedLifecycle) > 1 {
				return d.ExpectedLifecycle[1]
			}
			break
		}
	}
	// Fallback: pre-contract naming conventions
	if obj.LastApp {
		return "echo_object"
	}
	return "relationship_object"
}
