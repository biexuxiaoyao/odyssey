package noveldomain

// RelationshipState captures the bidirectional perception of a relationship
// between two characters — how each character perceives the relationship
// compared to its actual state, and any misperceptions between them.
//
// Designed for the "中药味" novel's three core relationship pairs:
//   - song_wan-jiang_ci (宋晚-江辞)
//   - song_wan-su_nianbei (宋晚-苏念北)
//   - jiang_ci-su_nianbei (江辞-苏念北)
type RelationshipState struct {
	PairID         string                  // "song_wan-jiang_ci", "song_wan-su_nianbei", etc.
	Dimensions     []RelationshipDimension // perceptual dimensions for this pair
	Misperceptions []Misperception         // gaps between perceived and actual state
}

// RelationshipDimension represents a single axis of relationship perception,
// tracking the actual state and how each character perceives it (0.0–1.0).
type RelationshipDimension struct {
	Name       string  // "emotional_distance", "trust", "knowledge_asymmetry", etc.
	Actual     float64 // actual state 0-1
	PerceivedA float64 // how character A perceives it
	PerceivedB float64 // how character B perceives it
}

// Misperception captures a gap between what characters believe about their
// relationship and what is actually true. These gaps drive narrative tension.
type Misperception struct {
	Type        string // "mutual", "one_sided", "time_lag", "self_fulfilling"
	Description string // human-readable summary
	A_Believes  string // what character A believes
	B_Believes  string // what character B believes
	ActualTruth string // what is actually true
}

// DefaultRelationshipStates returns the relationship states for all major pairs
// in 病怏怏的中药味 at the novel's midpoint (chapter 13 boundary).
// These are used as initial values; chapter-specific states are derived
// from world-engine event processing.
func DefaultRelationshipStates() []RelationshipState {
	return []RelationshipState{
		{
			PairID: "song_wan-jiang_ci",
			Dimensions: []RelationshipDimension{
				{Name: "emotional_distance", Actual: 0.85, PerceivedA: 0.30, PerceivedB: 0.90},
				{Name: "trust", Actual: 0.90, PerceivedA: 0.70, PerceivedB: 0.50},
				{Name: "knowledge_asymmetry", Actual: 0.80, PerceivedA: 0.20, PerceivedB: 0.90},
				{Name: "mutual_concern", Actual: 0.95, PerceivedA: 0.60, PerceivedB: 0.95},
				{Name: "unresolved_tension", Actual: 0.90, PerceivedA: 0.40, PerceivedB: 0.95},
			},
			Misperceptions: []Misperception{
				{
					Type:        "mutual",
					Description: "双方都以为对方不需要自己",
					A_Believes:  "江辞在躲她是因为讨厌或不感兴趣",
					B_Believes:  "宋晚好了就不再需要他了",
					ActualTruth: "宋晚一直在等他走近；江辞一直在等她不需要他——两个等待互为因果，形成闭环",
				},
				{
					Type:        "time_lag",
					Description: "宋晚的认知滞后于江辞的实际状态",
					A_Believes:  "江辞还在某处过着正常的生活",
					B_Believes:  "宋晚不需要知道他的状况",
					ActualTruth: "江辞的身体一直在恶化，但从未让她知道",
				},
				{
					Type:        "self_fulfilling",
					Description: "江辞的退缩创造了宋晚不追问的理由",
					A_Believes:  "他不联系我说明他不想联系",
					B_Believes:  "我不联系她是对她好",
					ActualTruth: "双方的不联系都源自同一个误解：'对方不需要'——这个误解被沉默滋养，最终变成现实",
				},
			},
		},
		{
			PairID: "song_wan-su_nianbei",
			Dimensions: []RelationshipDimension{
				{Name: "emotional_distance", Actual: 0.80, PerceivedA: 0.80, PerceivedB: 0.80},
				{Name: "trust", Actual: 0.60, PerceivedA: 0.30, PerceivedB: 0.60},
				{Name: "knowledge_asymmetry", Actual: 0.95, PerceivedA: 0.10, PerceivedB: 0.95},
				{Name: "information_broker", Actual: 0.90, PerceivedA: 0.00, PerceivedB: 0.90},
			},
			Misperceptions: []Misperception{
				{
					Type:        "one_sided",
					Description: "苏念北知道一切，宋晚什么都不知道",
					A_Believes:  "苏念北只是一个高中同学的朋友",
					B_Believes:  "宋晚不知道他知道的一切",
					ActualTruth: "苏念北是唯一知道江辞全部真相的人，但他尊重江辞的决定——直到江辞死后才告诉宋晚",
				},
			},
		},
		{
			PairID: "jiang_ci-su_nianbei",
			Dimensions: []RelationshipDimension{
				{Name: "emotional_distance", Actual: 0.20, PerceivedA: 0.30, PerceivedB: 0.20},
				{Name: "trust", Actual: 0.90, PerceivedA: 0.85, PerceivedB: 0.90},
				{Name: "shared_history", Actual: 0.95, PerceivedA: 0.90, PerceivedB: 0.95},
				{Name: "unspoken_contract", Actual: 0.85, PerceivedA: 0.80, PerceivedB: 0.85},
			},
			Misperceptions: []Misperception{
				{
					Type:        "mutual",
					Description: "苏念北知道江辞的决定是错的，但选择尊重——这个尊重本身可能是另一种形式的'不追问'",
					A_Believes:  "苏念北尊重他的决定",
					B_Believes:  "江辞需要他尊重这个决定",
					ActualTruth: "苏念北的'尊重'和江辞的'不打扰'是同一种沉默——他们都是用沉默来爱的人",
				},
			},
		},
	}
}

// RelationshipStateForChapter returns an adjusted relationship state for a
// specific chapter, applying chapter-level deltas to the default state.
// Returns nil if no relationships are defined for this chapter range.
func RelationshipStateForChapter(chapterNum int) []RelationshipState {
	if chapterNum < 1 || chapterNum > 25 {
		return nil
	}

	states := DefaultRelationshipStates()

	// Apply chapter-specific deltas based on narrative progression.
	// Key inflection points:
	//   ch01-07: 药味联结期 — emotional_distance decreases for song_wan-jiang_ci
	//   ch08-12: 退缩期 — emotional_distance increases, knowledge_asymmetry widens
	//   ch13-17: 分离期 — separate lives, all dimensions plateau
	//   ch18-19: 婚礼/药盒 — decisive miss, misperceptions peak
	//   ch20-22: 回响期 — look back, perceived distance closes for 宋晚
	//   ch23-25: 释放期 — all knowledge asymmetry resolves

	for i := range states {
		switch states[i].PairID {
		case "song_wan-jiang_ci":
			applySongWanJiangCiDeltas(&states[i], chapterNum)
		case "song_wan-su_nianbei":
			applySongWanSuNianbeiDeltas(&states[i], chapterNum)
		}
	}

	return states
}

func applySongWanJiangCiDeltas(state *RelationshipState, ch int) {
	for j := range state.Dimensions {
		d := &state.Dimensions[j]
		switch d.Name {
		case "emotional_distance":
			switch {
			case ch <= 4:
				d.Actual -= 0.15 // closeness builds
				d.PerceivedA -= 0.10
			case ch >= 8 && ch <= 12:
				d.Actual += 0.20 // retreat phase
			case ch >= 13 && ch <= 17:
				d.Actual += 0.30 // separation
			case ch >= 18:
				d.Actual += 0.35 // post-wedding
			case ch >= 20:
				d.PerceivedA -= 0.40 // body memory triggers realization
			}
		case "knowledge_asymmetry":
			switch {
			case ch >= 23:
				d.Actual -= 0.70     // truth revealed
				d.PerceivedA += 0.70 // Song Wan now knows
			}
		}
	}
}

func applySongWanSuNianbeiDeltas(state *RelationshipState, ch int) {
	for j := range state.Dimensions {
		d := &state.Dimensions[j]
		switch d.Name {
		case "knowledge_asymmetry":
			if ch >= 24 {
				d.Actual -= 0.90
				d.PerceivedA += 0.90 // Su Nianbei tells her everything
			}
		case "information_broker":
			if ch >= 24 {
				d.Actual -= 0.85 // contract fulfilled
			}
		}
	}
}

// MetaBelief 表示角色 A 对"角色 B 如何看待角色 A"的信念。
// 例如：江辞 believes 宋晚 thinks he doesn't love her (accuracy=0.2)
type MetaBelief struct {
	BelieverID  string  `json:"believer_id"`  // 谁持有这个信念（"江辞"）
	TargetID    string  `json:"target_id"`    // 关于谁（"宋晚"）
	SubjectID   string  `json:"subject_id"`   // 关于什么信念（"江辞的感情"）
	Content     string  `json:"content"`      // 信念内容（中文）
	Accuracy    float64 `json:"accuracy"`     // 0.0=完全错误, 1.0=完全正确
	LastUpdated int     `json:"last_updated"` // 章节号
}

// CharacterPair 追踪两个角色间的双向感知
type CharacterPair struct {
	CharacterA  string       `json:"character_a"`
	CharacterB  string       `json:"character_b"`
	MetaBeliefs []MetaBelief `json:"meta_beliefs"`
}

// AddMetaBelief 添加/更新 meta-belief
func (p *CharacterPair) AddMetaBelief(belief MetaBelief) {
	for i, mb := range p.MetaBeliefs {
		if mb.BelieverID == belief.BelieverID && mb.TargetID == belief.TargetID && mb.SubjectID == belief.SubjectID {
			p.MetaBeliefs[i] = belief
			return
		}
	}
	p.MetaBeliefs = append(p.MetaBeliefs, belief)
}

// DefaultCharacterPairs returns the initial meta-belief pairs for 江辞 and 宋晚.
func DefaultCharacterPairs() []CharacterPair {
	return []CharacterPair{
		{
			CharacterA: "江辞",
			CharacterB: "宋晚",
			MetaBeliefs: []MetaBelief{
				{
					BelieverID: "江辞", TargetID: "宋晚", SubjectID: "江辞对宋晚的感情",
					Content: "江辞认为宋晚觉得他在可怜她", Accuracy: 0.1, LastUpdated: 1,
				},
				{
					BelieverID: "宋晚", TargetID: "江辞", SubjectID: "江辞对她的感情",
					Content: "宋晚认为江辞只是出于同情才照顾她", Accuracy: 0.3, LastUpdated: 1,
				},
			},
		},
	}
}
