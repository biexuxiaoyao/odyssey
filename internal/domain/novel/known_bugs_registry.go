package noveldomain

// KnownBug represents a confirmed narrative bug that must remain classified
// as prose_unresolved — never as intentional_choice. These are real issues
// that quality pipelines should surface, not design decisions to protect.
//
// Each bug carries search keywords so that prose-visibility checks and
// E2E tests can verify the bug is detected without re-hardcoding the
// same strings across multiple test files.
type KnownBug struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Keywords    []string `json:"keywords"`
}

// GetKnownBugs returns the registry of confirmed narrative bugs for the
// current novel (zhongyaowei-specific). These entries MUST NOT appear in
// IntentionalRegistry — they are real unresolved issues, not intentional
// design choices.
//
// zhongyaowei-specific — rebuild per novel.
func GetKnownBugs() []KnownBug {
	return []KnownBug{
		{
			ID:          "kb_black_umbrella",
			Label:       "黑色歪骨伞",
			Description: "旧伞物件轨迹未闭合：ch02 出现，ch21 重现但未回收为闭合弧线",
			Keywords:    []string{"黑色歪骨伞", "歪骨伞", "伞骨"},
		},
		{
			ID:          "kb_milan_scent",
			Label:       "米兰味道",
			Description: "米兰味道 plot thread 在 bookkeeping 中标记为 resolved，但 prose 中缺乏可见闭合证据",
			Keywords:    []string{"米兰味道", "米兰"},
		},
	}
}

// KnownBugLabels returns just the Label strings for all known bugs.
// Convenience for test assertions that only need to iterate bug names.
func KnownBugLabels() []string {
	bugs := GetKnownBugs()
	labels := make([]string, len(bugs))
	for i, b := range bugs {
		labels[i] = b.Label
	}
	return labels
}

// IsKnownBug returns true if the given label matches a known bug entry.
func IsKnownBug(label string) bool {
	for _, b := range GetKnownBugs() {
		if b.Label == label {
			return true
		}
	}
	return false
}

// KnownBugKeywordsFor returns the keyword list for a known bug by label,
// or nil if the label is not a known bug.
func KnownBugKeywordsFor(label string) []string {
	for _, b := range GetKnownBugs() {
		if b.Label == label {
			return b.Keywords
		}
	}
	return nil
}
