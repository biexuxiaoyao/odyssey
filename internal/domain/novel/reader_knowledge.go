package noveldomain

import (
	"fmt"
	"strings"
)

// ReaderKnowledgeGap quantifies the dramatic irony gap between what the reader
// knows and what the POV character knows at a specific chapter point.
//
// "The reader holds her breath because she knows the bomb is under the table,
//
//	but the characters are arguing about wine." — Hitchcock on dramatic irony.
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
	ReaderKnownFacts []string             `json:"reader_known_facts"`
	POVKnownFacts    []string             `json:"pov_known_facts"`
	ReaderOnlyFacts  []string             `json:"reader_only_facts"` // dramatic irony
	POVOnlyFacts     []string             `json:"pov_only_facts"`    // hidden from reader
	IronyScore       float64              `json:"irony_score"`       // 0-1 scale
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
			if !factVisibleToReaderByChapter(fact, chapterNum) {
				continue
			}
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
				if !factVisibleToReaderByChapter(fact, chapterNum) {
					continue
				}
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

func factVisibleToReaderByChapter(fact string, chapterNum int) bool {
	firstVisible := map[string]int{
		"小学三年级心脏手术，住院两个月":  1,
		"最好的朋友来一次就不再来了":    1,
		"母亲从来不问父亲什么时候回家":   1,
		"江辞在宝塔路上绕路等她":      1,
		"初中毕业收到一封信，以为是别人的": 6,
		"小学被孤立——'他有怪味'":    1,
		"初中被叫'药罐子'但宋晚不嫌弃":  2,
		"宋晚的药味在变淡":         7,
		"她跑完了八百米":          8,
		"她结婚了":             18,
		"看过江辞半夜哮喘发作":       10,
		"江辞在躲宋晚":           10,
		"江辞存着宋晚的照片":        24,
		"婚礼红包是江辞给的":        24,
		"江辞烧了一些东西但不知道是什么":  21,
		"出轨导致离婚":           23,
		"没有孩子":             23,
	}
	if chapter, ok := firstVisible[fact]; ok {
		return chapter <= chapterNum
	}
	return true
}

// SomaticMarkerCategory defines the sensory channel of a marker.
type SomaticMarkerCategory string

const (
	MarkerVisual    SomaticMarkerCategory = "visual"
	MarkerAuditory  SomaticMarkerCategory = "auditory"
	MarkerTactile   SomaticMarkerCategory = "tactile"
	MarkerOlfactory SomaticMarkerCategory = "olfactory"
)

// SomaticMarker 表示一个可被读者感知的角色躯体标记。
// 躯体标记是小说情感传递的核心载体（余华/张爱玲风格要求），
// 通过身体状态变化暗示心理变化，而非直接心理描写。
type SomaticMarker struct {
	ID             string                `json:"id"`
	CharacterID    string                `json:"character_id"`
	Category       SomaticMarkerCategory `json:"category"`
	Description    string                `json:"description"`
	Baseline       string                `json:"baseline"`        // 初始状态（如"嘴唇颜色浅"）
	Trajectory     string                `json:"trajectory"`      // 变化轨迹（如"从苍白到红润"）
	EmotionalProxy string                `json:"emotional_proxy"` // 映射的情绪（如"健康好转→退缩开始"）
	CurrentValue   float64               `json:"current_value"`   // 0.0(baseline) ~ 1.0(fully changed)
	LastUpdated    int                   `json:"last_updated"`    // 章节号
}

// DefaultSomaticMarkers returns the initial somatic markers for key characters.
func DefaultSomaticMarkers() []SomaticMarker {
	return []SomaticMarker{
		// 宋晚
		{ID: "song_lip", CharacterID: "宋晚", Category: MarkerVisual,
			Description: "唇色", Baseline: "苍白（术后循环差）",
			Trajectory: "从苍白到红润", EmotionalProxy: "健康好转→江辞开始退缩",
			CurrentValue: 0.0, LastUpdated: 1},
		{ID: "song_walking", CharacterID: "宋晚", Category: MarkerVisual,
			Description: "走路速度", Baseline: "慢（心脏限制）",
			Trajectory: "从慢到正常", EmotionalProxy: "行动力恢复→不再需要被等",
			CurrentValue: 0.0, LastUpdated: 1},
		{ID: "song_hand_chest", CharacterID: "宋晚", Category: MarkerTactile,
			Description: "闻药味时右手按左胸", Baseline: "不自觉的仪式动作",
			Trajectory: "从每次闻到都按到不再需要按", EmotionalProxy: "身体记忆的消退",
			CurrentValue: 0.0, LastUpdated: 1},
		{ID: "song_hand_temp", CharacterID: "宋晚", Category: MarkerTactile,
			Description: "手温", Baseline: "凉（循环差）",
			Trajectory: "从凉到暖", EmotionalProxy: "身体回暖=情感开放的物理隐喻",
			CurrentValue: 0.0, LastUpdated: 1},
		// 江辞
		{ID: "jiang_breath", CharacterID: "江辞", Category: MarkerAuditory,
			Description: "呼吸节奏", Baseline: "控制下的平稳",
			Trajectory: "从平稳到加重（ch19-21哮喘恶化）", EmotionalProxy: "肺活量=叙事倒计时",
			CurrentValue: 0.0, LastUpdated: 1},
		{ID: "jiang_cough", CharacterID: "江辞", Category: MarkerAuditory,
			Description: "抽烟后的咳嗽链", Baseline: "吸烟后断续咳嗽",
			Trajectory: "从偶尔到频繁", EmotionalProxy: "被压抑的情绪通过身体泄露",
			CurrentValue: 0.0, LastUpdated: 1},
		{ID: "jiang_medicine", CharacterID: "江辞", Category: MarkerOlfactory,
			Description: "中药味附着", Baseline: "身上总有中药味",
			Trajectory: "从浓到淡", EmotionalProxy: "中药味scentLevel 1.0→0.0的身体映射",
			CurrentValue: 1.0, LastUpdated: 1},
	}
}

// buildDramaticIronySection renders the dramatic irony prompt section,
// highlighting ReaderOnlyFacts that create tension.
func buildDramaticIronySection(snap *ReaderKnowledgeSnapshot) string {
	if snap == nil || len(snap.ReaderOnlyFacts) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n=== 戏剧反讽（读者知道但当前POV不知道）===\n")
	for _, fact := range snap.ReaderOnlyFacts {
		b.WriteString(fmt.Sprintf("- 读者知道「%s」，但%s不知道\n", fact, snap.POVCharacter))
	}
	if snap.IronyScore > 0 {
		b.WriteString(fmt.Sprintf("反讽强度：%.2f\n", snap.IronyScore))
	}
	return b.String()
}

// buildSomaticMarkerSection renders the somatic marker prompt section.
func buildSomaticMarkerSection() string {
	markers := DefaultSomaticMarkers()
	if len(markers) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n=== 躯体标记状态（感官线索） ===\n")

	// Group by character
	charMarkers := make(map[string][]SomaticMarker)
	for _, m := range markers {
		charMarkers[m.CharacterID] = append(charMarkers[m.CharacterID], m)
	}

	for _, charID := range []string{"宋晚", "江辞"} {
		ms, ok := charMarkers[charID]
		if !ok {
			continue
		}
		var parts []string
		for _, m := range ms {
			parts = append(parts, fmt.Sprintf("%s：%s（%s）", m.Description, m.Trajectory, m.EmotionalProxy))
		}
		b.WriteString(charID)
		b.WriteString("：")
		b.WriteString(strings.Join(parts, "，"))
		b.WriteString("\n")
	}
	return b.String()
}
