package noveldomain

import "strings"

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
}

func NormalizeReaderPanelReview(review *ReaderPanelReview) ReaderSignalSummary {
	s := ReaderSignalSummary{ReaderRisk: "low", ReaderConfidence: "high"}
	if review == nil {
		s.ReaderRisk = "medium"
		s.ReaderConfidence = "low"
		s.ReaderDebt = 1
		s.Fallbacks = append(s.Fallbacks, "reader_panel_missing")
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
	s.ReaderRisk = "low"
	if critical > 0 || s.ReaderDebt >= 7 {
		s.ReaderRisk = "high"
	} else if notable > 0 || s.ReaderDebt >= 3 || len(s.Fallbacks) > 0 {
		s.ReaderRisk = "medium"
	}
	s.ReaderConfidence = "high"
	if len(s.Fallbacks) >= 2 || len(review.Perspectives) == 0 {
		s.ReaderConfidence = "low"
	} else if len(s.Fallbacks) == 1 || lowConfidence > 0 {
		s.ReaderConfidence = "medium"
	}
	if len(s.Findings) > 12 {
		s.Findings = s.Findings[:12]
	}
	if len(s.ReaderStrengths) > 8 {
		s.ReaderStrengths = s.ReaderStrengths[:8]
	}
	return s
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
