package noveldomain

// CognitiveClosureExpectation defines a cognitive gap between two characters
// that the narrative is expected to close by a specific chapter.
//
// These are the single source of truth for the final audit's cognitive
// closure check. The audit logic (checkCognitiveClosureGaps) consumes
// this registry instead of maintaining an inline hardcoded list.
//
// zhongyaowei-specific — rebuild per novel's character relationship graph.
type CognitiveClosureExpectation struct {
	GapID                  string `json:"gap_id"`
	Description            string `json:"description"`
	CharacterA             string `json:"character_a"`
	CharacterB             string `json:"character_b"`
	ExpectedClosureChapter int    `json:"expected_closure_chapter"`
}

// GetCognitiveClosureExpectations returns all cognitive closure gaps that
// the final audit should verify. Each entry represents a piece of knowledge
// that one character lacks about another, with an expected chapter by which
// the gap should be narratively closed.
func GetCognitiveClosureExpectations() []CognitiveClosureExpectation {
	return []CognitiveClosureExpectation{
		{
			GapID:       "cg_song_letter",
			Description: "宋晚不知道信是写给她的",
			CharacterA:  "宋晚",
			CharacterB:  "江辞",
			ExpectedClosureChapter: 23,
		},
		{
			GapID:       "cg_song_prescription",
			Description: "宋晚不知道药方是为她调的",
			CharacterA:  "宋晚",
			CharacterB:  "江辞",
			ExpectedClosureChapter: 23,
		},
		{
			GapID:       "cg_song_station",
			Description: "宋晚不知道江辞去了车站",
			CharacterA:  "宋晚",
			CharacterB:  "江辞",
			ExpectedClosureChapter: 24,
		},
		{
			GapID:       "cg_song_wedding",
			Description: "宋晚不知道江辞去了婚礼",
			CharacterA:  "宋晚",
			CharacterB:  "江辞",
			ExpectedClosureChapter: 24,
		},
		{
			GapID:       "cg_song_medicine_box",
			Description: "宋晚不知道药盒被当成苏念北送的",
			CharacterA:  "宋晚",
			CharacterB:  "江辞",
			ExpectedClosureChapter: 24,
		},
		{
			GapID:       "cg_jiang_medicine_box",
			Description: "江辞不知道药盒是宋晚送的",
			CharacterA:  "江辞",
			CharacterB:  "宋晚",
			ExpectedClosureChapter: 24,
		},
	}
}

// CognitiveClosureKeywords returns the prose-visibility keywords for a given
// gap ID. These are used by isCognitiveGapClosedInline to verify that the
// expected chapter text contains closure evidence.
//
// Returns nil for unknown gap IDs (caller should treat as "assume closed").
func CognitiveClosureKeywords(gapID string) []string {
	keywords := map[string][]string{
		"cg_song_letter":        {"信", "信封", "药方", "十六岁", "调的方子"},
		"cg_song_prescription":  {"药方", "调", "她的体质", "加减"},
		"cg_song_station":       {"车站", "柱子", "送她", "候车室"},
		"cg_song_wedding":       {"婚礼", "酒店", "红包", "街对面", "淋雨"},
		"cg_song_medicine_box":  {"药盒", "没拆", "六年", "署名"},
		"cg_jiang_medicine_box": {"药盒", "没拆", "六年"},
	}
	return keywords[gapID]
}
