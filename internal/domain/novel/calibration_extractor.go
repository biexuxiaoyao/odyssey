package noveldomain

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// v1.0.1 Calibration: Marker Lexicon Extractor
//
// Extracts candidate marker words for a new work by analyzing chapter prose
// with simple rune-level frequency statistics and Chinese-language heuristics.
// No external NLP library required.

// MarkerLexicon holds extracted marker word lists for a new work.
type MarkerLexicon struct {
	BodyPainMarkers         []string `json:"body_pain_markers"`
	AbstractTragedyMarkers  []string `json:"abstract_tragedy_markers"`
	EmbodimentSensoryMarkers []string `json:"embodiment_sensory_markers"`
}

// ── Heuristic Chinese character sets ──────────────────────────────────
//
// These sets capture Chinese characters that are universally associated with
// each marker category, independent of any specific novel. They serve as a
// coarse sieve to filter extracted high-frequency runes into categories.

// heuristicBodyRunes captures characters associated with body parts, pain,
// physical actions, and somatic symptoms.
var heuristicBodyRunes = []rune{
	'手', '脚', '头', '脸', '眼', '目', '口', '耳', '鼻', '舌',
	'心', '胸', '腹', '腰', '腿', '肩', '颈', '眉', '唇', '齿',
	'骨', '血', '泪', '汗', '疼', '痛', '酸', '胀', '麻', '痒',
	'咳', '喘', '呼', '吸', '握', '抓', '抱', '拉', '推', '按',
	'摸', '拍', '打', '站', '坐', '躺', '跪', '走', '跑', '跳',
	'转', '低', '抬', '伸', '缩', '抖', '颤', '淋', '滴', '湿',
	'烧', '烫', '贴', '靠', '搂', '揽', '扶', '撑',
}

// heuristicAbstractRunes captures characters associated with abstract
// emotion, cognitive verbs, conjunctions (telling rather than showing),
// and fate-related vocabulary.
var heuristicAbstractRunes = []rune{
	'但', '却', '虽', '然', '而', '且', '或', '若', '如', '便',
	'悲', '伤', '哀', '愁', '忧', '郁', '烦', '恼', '恨', '怨',
	'悔', '憾', '怜', '惜', '怅', '惘', '叹', '息',
	'想', '觉', '知', '明', '认', '猜', '疑', '信', '记', '忘',
	'盼', '望', '希', '愿', '欲', '羡', '慕',
	'命', '运', '缘', '分', '情', '感', '绪', '思', '念', '忆',
	'寂', '寞', '孤', '独', '虚', '空',
	'真', '假', '错', '是', '非', '因', '果',
}

// heuristicSensoryRunes captures characters associated with sensory
// perception: sight, sound, smell, taste, touch, temperature, light.
var heuristicSensoryRunes = []rune{
	'看', '见', '瞧', '盯', '望', '观', '睹', '视',
	'听', '闻', '嗅', '尝', '品', '味', '触',
	'香', '臭', '甜', '苦', '辣', '咸', '酸', '淡', '浓',
	'清', '浑', '亮', '暗', '明', '黑', '白', '红', '绿',
	'蓝', '黄', '紫', '灰', '光', '影', '色', '声', '音',
	'响', '静', '寂', '默', '闹', '喧',
	'滑', '涩', '糙', '硬', '软', '松', '紧', '重', '轻',
}

// ── Reader helpers ─────────────────────────────────────────────────────

// readChapterTexts reads all .txt files in the given directory and returns
// their concatenated content.
func readChapterTexts(chapterDir string) (string, error) {
	entries, err := os.ReadDir(chapterDir)
	if err != nil {
		return "", fmt.Errorf("read chapter dir %s: %w", chapterDir, err)
	}

	var texts []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(chapterDir, e.Name()))
		if err != nil {
			return "", fmt.Errorf("read %s: %w", e.Name(), err)
		}
		if len(data) > 0 {
			texts = append(texts, string(data))
		}
	}

	if len(texts) == 0 {
		return "", fmt.Errorf("no .txt files found in %s", chapterDir)
	}

	return strings.Join(texts, "\n"), nil
}

// countRuneFrequency returns a frequency map of all runes in the text.
func countRuneFrequency(text string) map[rune]int {
	freq := make(map[rune]int)
	for _, r := range text {
		// Skip whitespace, punctuation, and non-CJK characters for cleaner results.
		if r < 0x4E00 || r > 0x9FFF {
			continue
		}
		freq[r]++
	}
	return freq
}

// extractByCategory filters runes that belong to the given heuristic set,
// sorts them by frequency descending, and returns the top N as strings.
func extractByCategory(freq map[rune]int, heuristic []rune, topN int) []string {
	heuristicSet := make(map[rune]bool, len(heuristic))
	for _, r := range heuristic {
		heuristicSet[r] = true
	}

	type runeFreq struct {
		r rune
		n int
	}

	var candidates []runeFreq
	for r, n := range freq {
		if heuristicSet[r] {
			candidates = append(candidates, runeFreq{r, n})
		}
	}

	// Sort by frequency descending.
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].n != candidates[j].n {
			return candidates[i].n > candidates[j].n
		}
		return candidates[i].r < candidates[j].r
	})

	// Take top N.
	if len(candidates) > topN {
		candidates = candidates[:topN]
	}

	result := make([]string, len(candidates))
	for i, c := range candidates {
		result[i] = string(c.r)
	}
	return result
}

// ── Public API ──────────────────────────────────────────────────────────

const defaultTopN = 25

// ExtractMarkerLexicon analyzes prose files from a chapter directory
// and extracts candidate marker words by frequency analysis.
//
//   - chapterDir: path to directory containing *.txt chapter prose files
//   - existingLexicon: the reference lexicon (from 中药味) for diff comparison.
//     May be nil (no diff is computed within this function — use
//     computeLexiconDiff or GenerateCalibrationReport for diffs).
//
// Returns: extracted lexicon for the new work.
func ExtractMarkerLexicon(chapterDir string, existingLexicon *MarkerLexicon) (*MarkerLexicon, error) {
	text, err := readChapterTexts(chapterDir)
	if err != nil {
		return nil, err
	}

	freq := countRuneFrequency(text)

	lex := &MarkerLexicon{
		BodyPainMarkers:         extractByCategory(freq, heuristicBodyRunes, defaultTopN),
		AbstractTragedyMarkers:  extractByCategory(freq, heuristicAbstractRunes, defaultTopN),
		EmbodimentSensoryMarkers: extractByCategory(freq, heuristicSensoryRunes, defaultTopN),
	}

	return lex, nil
}

// computeLexiconDiff compares an extracted lexicon against a reference
// (existing) lexicon and categorizes markers as new, shared, or missing.
//
// Comparison is character-level: each marker string in the extracted lexicon
// is compared against each marker string in the reference lexicon. A marker
// is "new" if it does not appear in the reference list; "shared" if it does;
// and "missing" if it appears in reference but not in extracted.
//
// For multi-character reference markers (e.g. "胸口"), the comparison also
// checks whether any individual character appears in the extracted list,
// so that "胸" or "口" in extracted is treated as partial overlap.
func computeLexiconDiff(extracted, existing *MarkerLexicon) *LexiconDiff {
	diff := &LexiconDiff{}

	// Collect all extracted markers into a set.
	extractedSet := make(map[string]bool)
	for _, m := range extracted.BodyPainMarkers {
		extractedSet[m] = true
	}
	for _, m := range extracted.AbstractTragedyMarkers {
		extractedSet[m] = true
	}
	for _, m := range extracted.EmbodimentSensoryMarkers {
		extractedSet[m] = true
	}

	// Collect all reference markers and their constituent characters.
	refSet := make(map[string]bool)
	refChars := make(map[rune]bool) // all characters appearing in any ref marker
	for _, m := range existing.BodyPainMarkers {
		refSet[m] = true
		for _, r := range m {
			refChars[r] = true
		}
	}
	for _, m := range existing.AbstractTragedyMarkers {
		refSet[m] = true
		for _, r := range m {
			refChars[r] = true
		}
	}
	for _, m := range existing.EmbodimentSensoryMarkers {
		refSet[m] = true
		for _, r := range m {
			refChars[r] = true
		}
	}

	// Classify extracted markers.
	for m := range extractedSet {
		if refSet[m] {
			diff.SharedMarkers = append(diff.SharedMarkers, m)
		} else {
			diff.NewMarkers = append(diff.NewMarkers, m)
		}
	}

	// Classify reference markers as missing if neither the full string
	// nor any of its constituent characters appear in extracted set.
	for m := range refSet {
		if extractedSet[m] {
			continue // already counted as shared
		}
		// Check character-level overlap.
		hasCharOverlap := false
		for _, r := range m {
			if extractedSet[string(r)] {
				hasCharOverlap = true
				break
			}
		}
		if !hasCharOverlap {
			diff.MissingMarkers = append(diff.MissingMarkers, m)
		}
	}

	// Sort results for deterministic output.
	sort.Strings(diff.NewMarkers)
	sort.Strings(diff.SharedMarkers)
	sort.Strings(diff.MissingMarkers)

	return diff
}
