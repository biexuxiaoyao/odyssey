package noveldomain

import (
	"math"
	"strings"
)

type ReaderFinding struct {
	Source      string            `json:"source"`
	Perspective ReaderPerspective `json:"perspective,omitempty"`
	Chapter     string            `json:"chapter,omitempty"`
	Type        ObservationType   `json:"type"`
	Severity    string            `json:"severity,omitempty"`
	Confidence  string            `json:"confidence,omitempty"`
	Text        string            `json:"text"`
}

type ReaderSignalSummary struct {
	ReaderRisk       string          `json:"reader_risk"`
	ReaderConfidence string          `json:"reader_confidence"`
	ReaderDebt       int             `json:"reader_debt"`
	ReaderStrengths  []ReaderFinding `json:"reader_strengths,omitempty"`
	Findings         []ReaderFinding `json:"findings,omitempty"`
	Fallbacks        []string        `json:"fallbacks,omitempty"`

	// Continuous scoring fields (v0.5.1-P0-2).
	// Each field represents a dimension of reader-panel quality:
	// - PerspectiveCompleteness: ratio of perspectives with observations vs total.
	// - IssueSeverityScore: weighted severity of issues (1.0 = all mild, 0.0 = all critical).
	// - AftertasteCompleteness: ratio of filled aftertaste items vs total.
	// - CrossCuttingRichness: richness of cross-cutting patterns (0-1).
	// - ConfidencePenalty: deduction from confidence gaps or fallback reliance.
	PerspectiveCompleteness float64 `json:"-"`
	IssueSeverityScore      float64 `json:"-"`
	AftertasteCompleteness  float64 `json:"-"`
	CrossCuttingRichness    float64 `json:"-"`
	ConfidencePenalty       float64 `json:"-"`
}

func NormalizeReaderPanelReview(review *ReaderPanelReview) ReaderSignalSummary {
	s := ReaderSignalSummary{ReaderRisk: "low", ReaderConfidence: "high"}
	if review == nil {
		s.ReaderRisk = "medium"
		s.ReaderConfidence = "low"
		s.ReaderDebt = 1
		s.Fallbacks = append(s.Fallbacks, "reader_panel_missing")
		// Continuous defaults for nil review: zero coverage, neutral severity,
		// significant confidence penalty.
		s.PerspectiveCompleteness = 0
		s.IssueSeverityScore = 0.7
		s.AftertasteCompleteness = 0
		s.CrossCuttingRichness = 0
		s.ConfidencePenalty = 20
		return s
	}
	s.Fallbacks = append(s.Fallbacks, review.Fallbacks...)
	seenPerspective := map[ReaderPerspective]bool{}
	critical, notable, mild, lowConfidence := 0, 0, 0, 0
	for _, pr := range review.Perspectives {
		pid := pr.Perspective.ID
		seenPerspective[pid] = true
		if len(pr.Observations) == 0 {
			s.Fallbacks = append(s.Fallbacks, string(pid)+":empty_observations")
			continue
		}
		for _, obs := range pr.Observations {
			obs = normalizeObservation(obs)
			f := ReaderFinding{Source: "reader_panel", Perspective: pid, Chapter: obs.Chapter, Type: obs.Type, Severity: obs.Severity, Confidence: obs.Confidence, Text: obs.Text}
			if obs.Type == ObservationStrength || obs.Type == ObservationResonance {
				s.ReaderStrengths = append(s.ReaderStrengths, f)
				continue
			}
			if obs.Type == ObservationIssue || obs.Type == ObservationQuestion {
				s.Findings = append(s.Findings, f)
				if obs.Type == ObservationIssue {
					switch obs.Severity {
					case "critical":
						critical++
					case "notable":
						notable++
					default:
						mild++
					}
				}
			}
			if obs.Confidence == "low" {
				lowConfidence++
			}
		}
	}
	for _, pp := range DefaultPerspectives() {
		if !seenPerspective[pp.ID] {
			s.ReaderDebt++
			s.Fallbacks = append(s.Fallbacks, string(pp.ID)+":missing_perspective")
		}
	}
	if len(review.Aftertaste) == 0 {
		s.ReaderDebt++
		s.Fallbacks = append(s.Fallbacks, "aftertaste_missing")
	}
	if len(review.CrossCutting) == 0 {
		s.ReaderDebt++
		s.Fallbacks = append(s.Fallbacks, "cross_cutting_missing")
	}
	for i := range review.Aftertaste {
		if strings.TrimSpace(review.Aftertaste[i].Question.Question) == "" || strings.TrimSpace(review.Aftertaste[i].Signal) == "" {
			s.ReaderDebt++
			s.Fallbacks = append(s.Fallbacks, "aftertaste_incomplete")
			break
		}
	}
	s.ReaderDebt += critical*3 + notable*2 + mild + lowConfidence

	// Categorize findings by detection type for expanded fallback coverage (v0.5.1-P0-2).
	categorizeFindingsIntoFallbacks(&s)

	// Compute continuous scoring fields (v0.5.1-P0-2) and derive three-tier
	// labels from the continuous score as the canonical output.
	// ReaderRisk and ReaderConfidence are kept for backward compatibility
	// but are now derived from continuous thresholds rather than crude
	// counter-based three-tier mapping.
	computeContinuousReaderFields(&s, review, seenPerspective, critical, notable, mild, lowConfidence)
	readerScore := readerSignalsToScore(s)
	switch {
	case readerScore >= 70:
		s.ReaderRisk = "low"
		s.ReaderConfidence = "high"
	case readerScore >= 40:
		s.ReaderRisk = "medium"
		s.ReaderConfidence = "medium"
	default:
		s.ReaderRisk = "high"
		s.ReaderConfidence = "low"
	}
	if len(s.Findings) > 12 {
		s.Findings = s.Findings[:12]
	}
	if len(s.ReaderStrengths) > 8 {
		s.ReaderStrengths = s.ReaderStrengths[:8]
	}

	return s
}

// computeContinuousReaderFields populates the continuous scoring dimensions
// from the data already collected during normalize.
func computeContinuousReaderFields(s *ReaderSignalSummary, review *ReaderPanelReview, seenPerspective map[ReaderPerspective]bool, critical, notable, mild, lowConfidence int) {
	// PerspectiveCompleteness: ratio of filled perspectives.
	totalPerspectives := len(DefaultPerspectives())
	if totalPerspectives > 0 {
		filled := len(seenPerspective)
		s.PerspectiveCompleteness = float64(filled) / float64(totalPerspectives)
	}

	// IssueSeverityScore: weighted severity (1.0 = all mild / no issues).
	totalIssues := critical + notable + mild
	if totalIssues > 0 {
		weighted := float64(mild)*1.0 + float64(notable)*0.5 + float64(critical)*0.0
		s.IssueSeverityScore = weighted / float64(totalIssues)
	} else {
		s.IssueSeverityScore = 1.0
	}

	// AftertasteCompleteness: ratio of filled aftertaste items.
	totalAftertaste := len(DefaultAftertasteQuestions())
	if totalAftertaste > 0 {
		s.AftertasteCompleteness = float64(len(review.Aftertaste)) / float64(totalAftertaste)
	}

	// CrossCuttingRichness: scaled by cross-cutting count.
	crossCuttingCount := len(review.CrossCutting)
	s.CrossCuttingRichness = math.Min(float64(crossCuttingCount)/3.0, 1.0)

	// ConfidencePenalty: each fallback costs 4 pts, each low-confidence obs costs 2 pts.
	s.ConfidencePenalty = float64(len(s.Fallbacks))*4 + float64(lowConfidence)*2
	if s.ConfidencePenalty > 35 {
		s.ConfidencePenalty = 35
	}
}

// readerSignalsToScore converts a ReaderSignalSummary to a continuous 0-100
// score using weighted sub-dimensions. Replaces the old three-tier
// (low=100/medium=65/high=30) mapping.
func readerSignalsToScore(s ReaderSignalSummary) float64 {
	baseScore := s.PerspectiveCompleteness*20 +
		s.IssueSeverityScore*40 +
		s.AftertasteCompleteness*20 +
		s.CrossCuttingRichness*20
	result := baseScore - s.ConfidencePenalty
	if result < 0 {
		result = 0
	}
	if result > 100 {
		result = 100
	}
	return result
}

// categorizeFindingsIntoFallbacks scans findings for deterministic detection-type
// prefixes and adds corresponding fallback entries so that downstream scoring can
// account for the breadth of detected issue categories.
func categorizeFindingsIntoFallbacks(s *ReaderSignalSummary) {
	prefixes := []string{
		"silence:", "voice:", "fatigue:", "rhythm:",
		"pacing:", "depth:", "object:", "motif:",
	}
	seen := make(map[string]bool)
	for _, f := range s.Findings {
		for _, p := range prefixes {
			cat := p[:len(p)-1] // strip trailing ":"
			if strings.HasPrefix(f.Text, p) && !seen[cat] {
				seen[cat] = true
				s.Fallbacks = append(s.Fallbacks, "deterministic:"+cat)
			}
		}
	}
}

func normalizeObservation(obs ReaderObservation) ReaderObservation {
	if obs.Type == "" {
		obs.Type = ObservationQuestion
	}
	if strings.TrimSpace(obs.Text) == "" {
		obs.Text = "reader observation missing text"
	}
	if obs.Confidence == "" {
		obs.Confidence = "medium"
	}
	if obs.Type == ObservationIssue && obs.Severity == "" {
		obs.Severity = "notable"
	}
	return obs
}
