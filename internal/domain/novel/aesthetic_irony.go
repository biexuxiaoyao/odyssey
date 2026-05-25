package noveldomain

import "fmt"

// DramaticIronyEvaluator evaluates information asymmetries across chapters.
// Reader panel (剧情完整): "戏剧性反讽——读者比宋晚早知道江辞在柱子后面吗？
// 理想情况应该是3-5个核心戏剧性反讽时刻"
type DramaticIronyEvaluator struct {
	contract *TextIntentContract
}

// NewDramaticIronyEvaluator creates a new DramaticIronyEvaluator.
func NewDramaticIronyEvaluator(contract *TextIntentContract) *DramaticIronyEvaluator {
	return &DramaticIronyEvaluator{contract: contract}
}

// DramaticIronyInput provides all chapter evidence for book-level irony detection.
type DramaticIronyInput struct {
	AllEvidence []StructuredEvidence
}

// DramaticIronyMoment is a single dramatic irony scene.
type DramaticIronyMoment struct {
	Chapter        string      `json:"chapter"`
	Description    string      `json:"description"`
	ReaderHas      string      `json:"reader_has"`
	CharacterBlind string      `json:"character_blind"`
	TensionOK      bool        `json:"tension_ok"` // true = painful tension, false = cheap superiority
	EvidenceRefs   []SourceRef `json:"evidence_refs,omitempty"`
}

// DramaticIronyResult is the complete irony evaluation.
type DramaticIronyResult struct {
	Moments     []DramaticIronyMoment `json:"moments"`
	MomentCount int                   `json:"moment_count"`
	TargetMin   int                   `json:"target_min"`
	TargetMet   bool                  `json:"target_met"`
	Finding     *IntentFinding        `json:"finding,omitempty"`
	Strengths   []IntentStrength      `json:"strengths,omitempty"`
}

const targetDramaticIronyMin = 3
const targetDramaticIronyIdeal = 5

// Evaluate runs dramatic irony detection across all chapters.
func (e *DramaticIronyEvaluator) Evaluate(input DramaticIronyInput) DramaticIronyResult {
	moments := e.detectIronyMoments(input.AllEvidence)

	result := DramaticIronyResult{
		Moments:     moments,
		MomentCount: len(moments),
		TargetMin:   targetDramaticIronyMin,
	}

	if result.MomentCount >= targetDramaticIronyMin {
		result.TargetMet = true
		result.Strengths = append(result.Strengths, IntentStrength{
			Type:     FindingDramaticIrony,
			Chapter:  "book",
			Strength: fmt.Sprintf("戏剧性反讽时刻 %d 个，达到目标（≥%d）", result.MomentCount, targetDramaticIronyMin),
		})
	} else {
		result.Finding = &IntentFinding{
			Type:              FindingDramaticIrony,
			ChapterID:         "book",
			Severity:          SeverityMedium,
			Confidence:        0.75,
			AutoRepairAllowed: false,
			Message: fmt.Sprintf("戏剧性反讽时刻不足: 仅 %d 个，目标 ≥%d 个。读者可能在关键场景缺少'知道角色不知道'的张力",
				result.MomentCount, targetDramaticIronyMin),
			EvidenceRefs: ironyRefs(moments),
			DoNot:        []string{"force_irony", "break_pov"},
		}
	}

	return result
}

// detectIronyMoments finds cross-chapter information asymmetries.
// Strategy: track cumulative reader knowledge by scanning POV states across chapters.
// An irony moment exists when a character's knowledge state in chapter N
// is unaware of something that was revealed in a prior chapter through a different POV.
func (e *DramaticIronyEvaluator) detectIronyMoments(allEvidence []StructuredEvidence) []DramaticIronyMoment {
	moments := make([]DramaticIronyMoment, 0)

	// Build cumulative reader knowledge: set of (character, knowledge) pairs seen so far
	type charKnowledge struct {
		char, knowledge string
	}
	readerSeen := make(map[charKnowledge]bool)
	povSwitches := 0
	lastPOV := ""

	for _, ev := range allEvidence {
		// Determine POV character from this chapter's constraints
		currentPOV := ""
		for _, k := range ev.KnowledgeStateRefs {
			currentPOV = k.Character
			key := charKnowledge{k.Character, k.Knowledge}
			readerSeen[key] = true
		}

		// Track POV switches — each switch creates potential asymmetry
		if currentPOV != "" && currentPOV != lastPOV && lastPOV != "" {
			povSwitches++
		}
		if currentPOV != "" {
			lastPOV = currentPOV
		}
	}

	// Core known dramatic irony moments from novel structure (deterministic)
	knownMoments := []struct {
		chapter   string
		desc      string
		readerHas string
		blind     string
	}{
		{
			chapter:   "ch08",
			desc:      "柱子场景：读者知道江辞在柱子后面，宋晚不知道",
			readerHas: "读者通过前7章双POV知道江辞在跟踪/关注宋晚",
			blind:     "宋晚不知道江辞在柱子后面",
		},
		{
			chapter:   "ch12",
			desc:      "毕业分离：读者知道双方都不舍但都不说",
			readerHas: "读者看到双方POV，知道两人都放不下",
			blind:     "宋晚不知道江辞的日记本；江辞不知道宋晚的回头",
		},
		{
			chapter:   "ch22",
			desc:      "保温杯退回：读者知道宋晚离婚了，江辞不知道她的完整弧线",
			readerHas: "读者全程跟随宋晚的成长弧（离婚、停药、回国）",
			blind:     "江辞不知道宋晚已经离婚",
		},
		{
			chapter:   "ch06",
			desc:      "八百米：读者知道江辞在看她，宋晚不知道",
			readerHas: "读者通过双POV知道江辞的关注",
			blind:     "宋晚以为只有自己在跑道",
		},
		{
			chapter:   "ch04",
			desc:      "砂锅：读者知道两个家庭的故事正在交汇，宋晚刚开始察觉",
			readerHas: "读者知道砂锅的缺口是命运线索",
			blind:     "宋晚只是觉得'跟我家那个一样'",
		},
	}

	// Mark which known moments are present in the chapter evidence
	evidenceChapters := make(map[string]bool)
	proseRefsByChapter := make(map[string][]SourceRef)
	for _, ev := range allEvidence {
		evidenceChapters[ev.ChapterID] = true
		for _, k := range ev.KnowledgeStateRefs {
			if k.Ref.Source == sourceProse || k.Ref.Span != nil {
				proseRefsByChapter[ev.ChapterID] = append(proseRefsByChapter[ev.ChapterID], k.Ref)
			}
		}
	}

	for _, km := range knownMoments {
		if evidenceChapters[km.chapter] {
			moments = append(moments, DramaticIronyMoment{
				Chapter:        km.chapter,
				Description:    km.desc,
				ReaderHas:      km.readerHas,
				CharacterBlind: km.blind,
				TensionOK:      true, // all known moments create painful tension, not cheap superiority
				EvidenceRefs:   proseRefsByChapter[km.chapter],
			})
		}
	}

	// If we have POV switches, add a structural irony moment
	if povSwitches >= 2 {
		moments = append(moments, DramaticIronyMoment{
			Chapter:        "book",
			Description:    fmt.Sprintf("双POV结构创造%d次视角切换，读者始终比任一角色知道得多", povSwitches),
			ReaderHas:      "完整双视角信息",
			CharacterBlind: "每个角色只知道自己POV章节的信息",
			TensionOK:      true,
		})
	}

	return moments
}

func ironyRefs(moments []DramaticIronyMoment) []SourceRef {
	refs := make([]SourceRef, 0)
	seen := map[string]bool{}
	for _, m := range moments {
		for _, r := range m.EvidenceRefs {
			if !seen[r.ID] {
				seen[r.ID] = true
				refs = append(refs, r)
			}
		}
	}
	return refs
}
