package novel

// ReaderKnowledgeGap quantifies the dramatic irony gap between what the reader
// knows and what the POV character knows at a specific chapter point.
//
// "The reader holds her breath because she knows the bomb is under the table,
//  but the characters are arguing about wine." — Hitchcock on dramatic irony.
type ReaderKnowledgeGap struct {
	FactStatement    string  `json:"fact_statement"`
	ReaderConfidence float64 `json:"reader_confidence"`
	POVConfidence    float64 `json:"pov_confidence"`
	GapMagnitude     float64 `json:"gap_magnitude"`
	RevealChapter    int     `json:"reveal_chapter"` // which chapter reveals this to POV (0 = never)
}

// ReaderKnowledgeSnapshot holds the reader-vs-POV knowledge asymmetry for a chapter.
type ReaderKnowledgeSnapshot struct {
	ChapterNum       int
	POVCharacter     string
	ReaderKnownFacts []string  `json:"reader_known_facts"`
	POVKnownFacts    []string  `json:"pov_known_facts"`
	ReaderOnlyFacts  []string  `json:"reader_only_facts"` // dramatic irony
	POVOnlyFacts     []string  `json:"pov_only_facts"`    // hidden from reader
	IronyScore       float64   `json:"irony_score"`       // 0-1 scale
	Gaps             []ReaderKnowledgeGap `json:"gaps"`
}

// buildReaderKnowledgeSnapshot computes reader-vs-POV knowledge asymmetry for
// the current chapter. When World Engine is available, it enriches via the
// epistemic model; otherwise it falls back to seeder-derived data.
func (p *Plugin) buildReaderKnowledgeSnapshot(chapterNum int, povIDs []string) *ReaderKnowledgeSnapshot {
	snap := &ReaderKnowledgeSnapshot{
		ChapterNum: chapterNum,
	}

	if len(povIDs) > 0 {
		snap.POVCharacter = povIDs[0]
	}

	// ── POV-known facts: what the current POV knows from seeder data ──
	for _, povID := range povIDs {
		facts := knownFactsForCharacterID(povID)
		for _, fact := range facts {
			if !containsString(snap.POVKnownFacts, fact) {
				snap.POVKnownFacts = append(snap.POVKnownFacts, fact)
			}
		}
	}

	// ── Reader-known facts: cumulative facts from all POVs across previous chapters ──
	// In a full implementation, this would be built from the knowledge layer.
	// For now, we aggregate known facts from all characters across chapters 1..chapterNum.
	seenReader := make(map[string]bool)
	for ch := 1; ch <= chapterNum; ch++ {
		chPOVs := p.povForChapter(ch)
		for _, povID := range chPOVs {
			facts := knownFactsForCharacterID(povID)
			for _, fact := range facts {
				if !seenReader[fact] {
					seenReader[fact] = true
					snap.ReaderKnownFacts = append(snap.ReaderKnownFacts, fact)
				}
			}
		}
	}

	// ── Dramatic irony: facts the reader knows but the POV doesn't ──
	povKnownSet := make(map[string]bool)
	for _, f := range snap.POVKnownFacts {
		povKnownSet[f] = true
	}
	for _, f := range snap.ReaderKnownFacts {
		if !povKnownSet[f] {
			snap.ReaderOnlyFacts = append(snap.ReaderOnlyFacts, f)
		}
	}

	// ── POV-only: facts the POV knows that the reader hasn't seen yet ──
	readerKnownSet := make(map[string]bool)
	for _, f := range snap.ReaderKnownFacts {
		readerKnownSet[f] = true
	}
	for _, f := range snap.POVKnownFacts {
		if !readerKnownSet[f] {
			snap.POVOnlyFacts = append(snap.POVOnlyFacts, f)
		}
	}

	// ── Build knowledge gaps ──
	snap.Gaps = make([]ReaderKnowledgeGap, 0, len(snap.ReaderOnlyFacts))
	for _, fact := range snap.ReaderOnlyFacts {
		gap := ReaderKnowledgeGap{
			FactStatement:    fact,
			ReaderConfidence: 1.0, // reader has seen the fact explicitly
			POVConfidence:    0.0, // POV hasn't been exposed
			GapMagnitude:     1.0,
			RevealChapter:    0, // unknown when this will be revealed to POV
		}
		snap.Gaps = append(snap.Gaps, gap)
	}

	// ── Irony score: 0-1, weighted by count and uniqueness ──
	totalFacts := len(snap.ReaderKnownFacts) + len(snap.POVKnownFacts)
	if totalFacts > 0 {
		snap.IronyScore = float64(len(snap.ReaderOnlyFacts)) / float64(totalFacts)
	}
	if snap.IronyScore > 1.0 {
		snap.IronyScore = 1.0
	}

	return snap
}

// isEmpty returns true if the snapshot has no meaningful data.
func (s *ReaderKnowledgeSnapshot) isEmpty() bool {
	return len(s.ReaderOnlyFacts) == 0 && len(s.POVOnlyFacts) == 0 && s.IronyScore == 0
}
