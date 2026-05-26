package noveldomain

import (
	"fmt"
	"strings"
)

// ChapterPurpose enumerates the structural role a chapter plays.
type ChapterPurpose string

const (
	PurposeEstablishBond          ChapterPurpose = "establish_bond"
	PurposeDeepenBond             ChapterPurpose = "deepen_bond"
	PurposeStartRetreat           ChapterPurpose = "start_retreat"
	PurposeConfirmRetreat         ChapterPurpose = "confirm_retreat"
	PurposeSeparateLives          ChapterPurpose = "separate_lives"
	PurposeDelayedReceipt         ChapterPurpose = "delayed_receipt"
	PurposeEchoPayoff             ChapterPurpose = "echo_payoff"
	PurposeRecognitionClosure     ChapterPurpose = "recognition_closure"
	PurposeReleaseWithoutResolution ChapterPurpose = "release_without_resolution"
)

// ChapterIntentPlan is the intermediate object between WorldStateSnapshot and
// ChapterRenderPackage. It answers: why this chapter must be this scene, not another.
type ChapterIntentPlan struct {
	ChapterID   string `json:"chapter_id"`
	ChapterNum  int    `json:"chapter_num"`

	ChapterPurpose      ChapterPurpose `json:"chapter_purpose"`
	PrimaryThread       string         `json:"primary_thread"`
	SecondaryThread     string         `json:"secondary_thread,omitempty"`

	SceneSelectionReason string   `json:"scene_selection_reason"`
	ReaderDelta          []string `json:"reader_delta,omitempty"`
	POVDelta             []string `json:"pov_delta,omitempty"`
	ReaderShouldNotKnow  []string `json:"reader_should_not_know,omitempty"`

	EmotionalCashout        []string `json:"emotional_cashout,omitempty"`
	RequiredActionEvidence  []string `json:"required_action_evidence,omitempty"`

	ObjectAgenda []IntentObjectAgenda `json:"object_agenda,omitempty"`
	MotifAgenda  []IntentMotifAgenda  `json:"motif_agenda,omitempty"`

	ForbiddenExplanations []string   `json:"forbidden_explanations,omitempty"`
	ForbiddenMoves        []string   `json:"forbidden_moves,omitempty"`

	RevisionFocus []string   `json:"revision_focus,omitempty"`
	EvidenceRefs  []SourceRef `json:"evidence_refs,omitempty"`
}

// IntentObjectAgenda tracks one object's stage transition for this chapter.
type IntentObjectAgenda struct {
	Name         string `json:"name"`
	CurrentStage string `json:"current_stage"`
	TargetStage  string `json:"target_stage"`
	WhyNow       string `json:"why_now"`
}

// IntentMotifAgenda tracks one motif's role transition for this chapter.
type IntentMotifAgenda struct {
	Motif       string `json:"motif"`
	CurrentRole string `json:"current_role"`
	TargetRole  string `json:"target_role"`
	WhyNow      string `json:"why_now"`
}

// BuildChapterIntentPlan produces a deterministic ChapterIntentPlan from the
// chapter definition, story contract, world snapshot, and optional revision feedback.
// It does not invent new facts — it converges existing inputs into a plan.
func BuildChapterIntentPlan(
	ch ChapterDef,
	contract StoryContract,
	snapshot WorldStateSnapshot,
	previousSummary string,
) ChapterIntentPlan {
	plan := ChapterIntentPlan{
		ChapterID:  fmt.Sprintf("ch%02d", ch.Number),
		ChapterNum: ch.Number,
	}

	plan.ChapterPurpose = inferChapterPurpose(ch, snapshot)
	plan.PrimaryThread, plan.SecondaryThread = inferThreads(ch, contract)
	plan.SceneSelectionReason = inferSceneReason(ch, plan)
	plan.ReaderDelta = inferReaderDelta(ch, snapshot)
	plan.POVDelta = inferPOVDelta(ch, snapshot)
	plan.ReaderShouldNotKnow = inferReaderShouldNotKnow(ch, snapshot)
	plan.EmotionalCashout = inferEmotionalCashout(ch)
	plan.RequiredActionEvidence = inferRequiredActionEvidence(ch)
	plan.ObjectAgenda = inferObjectAgenda(ch, contract)
	plan.MotifAgenda = inferMotifAgenda(ch)
	plan.ForbiddenExplanations = inferForbiddenExplanations(ch, contract)
	plan.ForbiddenMoves = contract.ForbiddenMoves
	plan.RevisionFocus = inferDefaultRevisionFocus(ch)

	return plan
}

// ─── inference helpers ───

func inferChapterPurpose(ch ChapterDef, snapshot WorldStateSnapshot) ChapterPurpose {
	// Primary signal: BeatType → purpose mapping
	switch ch.BeatType {
	case "meeting":
		return PurposeEstablishBond
	case "resonance", "warmth", "undercurrent":
		return PurposeDeepenBond
	case "first_retreat", "pretend_normal":
		return PurposeStartRetreat
	case "second_retreat", "decisive_miss":
		return PurposeConfirmRetreat
	case "separate_lives":
		return PurposeSeparateLives
	case "look_back":
		return PurposeEchoPayoff
	case "release":
		return PurposeRecognitionClosure
	}

	// Fallback: volume-based heuristic
	switch {
	case ch.Number <= 5:
		return PurposeEstablishBond
	case ch.Number <= 9:
		return PurposeDeepenBond
	case ch.Number <= 12:
		return PurposeStartRetreat
	case ch.Number <= 18:
		return PurposeSeparateLives
	case ch.Number <= 21:
		return PurposeDelayedReceipt
	case ch.Number <= 23:
		return PurposeEchoPayoff
	case ch.Number <= 24:
		return PurposeRecognitionClosure
	default:
		return PurposeReleaseWithoutResolution
	}
}

func inferThreads(ch ChapterDef, contract StoryContract) (primary, secondary string) {
	canonical := []string{"药味联结", "江辞的退缩", "宋晚的不追问", "迟到回执链"}

	chapterThreads := make(map[string]string)
	for _, t := range ch.PlotThreads {
		chapterThreads[t.Title] = t.Status
	}

	// Primary: select based on BeatType when it signals a clear main thread,
	// otherwise fall back to first progressed/resolved canonical thread.
	primary = primaryThreadByBeatType(ch)
	if primary == "" {
		// Fallback: first progressed/resolved/active canonical
		for _, canon := range canonical {
			if status, ok := chapterThreads[canon]; ok && (status == "progressed" || status == "resolved" || status == "active") {
				primary = canon
				break
			}
		}
	}
	if primary == "" {
		for _, t := range ch.PlotThreads {
			if t.Status == "progressed" || t.Status == "resolved" || t.Status == "active" {
				primary = t.Title
				break
			}
		}
	}
	if primary == "" && len(ch.PlotThreads) > 0 {
		primary = ch.PlotThreads[0].Title
	}
	// Last resort: volume-based default for chapters with no plot threads
	if primary == "" {
		switch {
		case ch.VolumeNum == 1:
			primary = "药味联结"
		case ch.VolumeNum == 2:
			primary = "宋晚的不追问"
		default:
			primary = "迟到回执链"
		}
	}

	// Secondary: next canonical thread not equal to primary, any status
	for _, canon := range canonical {
		if canon != primary {
			if status, ok := chapterThreads[canon]; ok && status != "" {
				secondary = canon
				break
			}
		}
	}

	return primary, secondary
}

func primaryThreadByBeatType(ch ChapterDef) string {
	switch ch.BeatType {
	case "meeting", "resonance", "warmth":
		return "药味联结"
	case "first_retreat", "second_retreat", "decisive_miss", "pretend_normal":
		return "江辞的退缩"
	case "undercurrent":
		// undercurrent can go either way; use volume context
		if ch.VolumeNum <= 1 {
			return "药味联结"
		}
		return "宋晚的不追问"
	case "separate_lives":
		return "宋晚的不追问"
	case "look_back", "release":
		return "迟到回执链"
	default:
		return ""
	}
}

func inferSceneReason(ch ChapterDef, plan ChapterIntentPlan) string {
	motifMap := map[string]string{
		"药味联结":   "药味作为联结机制的",
		"江辞的退缩":  "退缩作为因果源头的",
		"宋晚的不追问": "不追问作为双向错过的",
		"迟到回执链":  "迟到回执作为结构兑现的",
	}

	threadLabel := "叙事推进"
	if label, ok := motifMap[plan.PrimaryThread]; ok {
		threadLabel = label
	}

	switch plan.ChapterPurpose {
	case PurposeEstablishBond:
		return fmt.Sprintf("这是第一次让%s场景。两个保温杯、同款砂锅——药味从个人身体事实开始变成共同经验。", threadLabel)
	case PurposeDeepenBond:
		return fmt.Sprintf("这是%s场景，让药味从氛围变成关系温度计。", threadLabel)
	case PurposeStartRetreat:
		if ch.BeatType == "pretend_normal" {
			return fmt.Sprintf("这是%s场景，两个人都在假装正常——最后一次机会在走廊两端未兑现。", threadLabel)
		}
		return fmt.Sprintf("这是%s场景，第一次退缩不是内心戏而是具体动作。", threadLabel)
	case PurposeConfirmRetreat:
		return fmt.Sprintf("这是%s场景，退缩从决定变成事实——不是他拒绝了她，是他让她走了。", threadLabel)
	case PurposeSeparateLives:
		return fmt.Sprintf("这是%s场景，生活在继续但前面的沉默没有消失，只是转入看不见的后果。", threadLabel)
	case PurposeDelayedReceipt:
		return fmt.Sprintf("这是%s场景，前文的因果债开始安静地在正文中兑现。", threadLabel)
	case PurposeEchoPayoff:
		return fmt.Sprintf("这是%s场景，前文埋下的结构支点在此章产生回响——药味从私人联结变成世界回声。", threadLabel)
	case PurposeRecognitionClosure:
		return fmt.Sprintf("这是%s场景，迟到认知在此章完成闭合——不是重新相爱，而是终于知道当年发生过什么。", threadLabel)
	case PurposeReleaseWithoutResolution:
		return fmt.Sprintf("这是%s场景，认知闭合之后——没有释怀，就是继续活着。", threadLabel)
	default:
		return fmt.Sprintf("%s在此章推进。", threadLabel)
	}
}

func inferReaderDelta(ch ChapterDef, snapshot WorldStateSnapshot) []string {
	deltas := make([]string, 0, 3)

	switch ch.Number {
	case 1:
		deltas = append(deltas, "两个人都喝中药，但药味对他们是不同的东西")
		deltas = append(deltas, "宋晚被人离开过——她学会了不追")
		return deltas
	case 2:
		deltas = append(deltas, "江辞绕路等她——他不顺路")
		deltas = append(deltas, "宋晚发现了他绕路，但她没说")
		return deltas
	case 3:
		deltas = append(deltas, "江辞母亲无意间暴露了他小学被孤立的过去")
		deltas = append(deltas, "同款砂锅——两家厨房里煮着同样的苦")
		return deltas
	}

	// Generic delta based on chapter purpose and plot threads
	for _, t := range ch.PlotThreads {
		if t.Status == "progressed" || t.Status == "resolved" {
			deltas = append(deltas, fmt.Sprintf("%s：本章有推进", t.Title))
		}
	}

	// Check for foreshadowing payoffs
	for _, f := range ch.Foreshadowing {
		if f.Status == "resolved" {
			deltas = append(deltas, fmt.Sprintf("伏笔兑现：%s", f.Description))
		}
	}

	if len(deltas) == 0 {
		deltas = append(deltas, fmt.Sprintf("第%d章的世界状态变化被读者感知", ch.Number))
	}
	if len(deltas) > 3 {
		deltas = deltas[:3]
	}
	return deltas
}

func inferPOVDelta(ch ChapterDef, snapshot WorldStateSnapshot) []string {
	deltas := make([]string, 0, 2)

	switch ch.Number {
	case 8:
		deltas = append(deltas, "宋晚：第一次跑完八百米——她不再是一个病人了")
		deltas = append(deltas, "江辞：她身上没有药味了——他该走了")
		return deltas
	case 22:
		deltas = append(deltas, "宋晚：在米兰闻到药味——身体记忆先于意识")
		return deltas
	case 23:
		deltas = append(deltas, "宋晚：重读药方——他终于被读懂了，但来不及了")
		return deltas
	case 24:
		deltas = append(deltas, "宋晚：知道一切——'我什么都不知道'")
		return deltas
	}

	// Generic POV delta
	pov := strings.Split(ch.POV, "+")
	for _, p := range pov {
		p = strings.TrimSpace(p)
		if p != "" {
			deltas = append(deltas, fmt.Sprintf("%s：本章视角经历了新的认知或情感变化", p))
		}
	}
	if len(deltas) > 2 {
		deltas = deltas[:2]
	}
	return deltas
}

func inferReaderShouldNotKnow(ch ChapterDef, snapshot WorldStateSnapshot) []string {
	shouldNot := make([]string, 0, 3)

	for _, fact := range snapshot.ForbiddenFacts {
		if fact.Sensitivity == "secret" || fact.Sensitivity == "high" {
			shouldNot = append(shouldNot, fmt.Sprintf("读者仍不能知道：%s", fact.Statement))
		}
	}

	// Hard-coded never-reveal facts
	switch ch.Number {
	case 5:
		shouldNot = append(shouldNot, "日记上划掉的字——永远不能揭示内容")
	case 6:
		shouldNot = append(shouldNot, "信是谁写的——读者可以猜，但不能在正文中确认")
	}

	if len(shouldNot) > 3 {
		shouldNot = shouldNot[:3]
	}
	return shouldNot
}

func inferEmotionalCashout(ch ChapterDef) []string {
	cashouts := make([]string, 0, 2)

	switch ch.Number {
	case 1:
		cashouts = append(cashouts, "两个保温杯碰在一起的声音")
		return cashouts
	case 2:
		cashouts = append(cashouts, "递伞后不回头——他走进雨里书包湿了")
		cashouts = append(cashouts, "保温杯碰在一起的声音很清晰")
		return cashouts
	case 4:
		cashouts = append(cashouts, "'苦不苦。'——四个字准备了七天")
		return cashouts
	case 5:
		cashouts = append(cashouts, "毕业照快门按下时他没看镜头")
		cashouts = append(cashouts, "日记上划掉的字——纸破了")
		return cashouts
	case 6:
		cashouts = append(cashouts, "收到信但不追问——困惑本身即是情感")
		return cashouts
	case 7:
		cashouts = append(cashouts, "她等了一秒他没继续——第一次退缩落在动作里")
		return cashouts
	case 8:
		cashouts = append(cashouts, "关窗但不解释——他让她走了比拒绝更远")
		return cashouts
	case 9:
		cashouts = append(cashouts, "合上日记的动作很轻——承认已经是事实")
		return cashouts
	case 22:
		cashouts = append(cashouts, "闻到药味先站住——转三圈——喊名字——没人应答")
		cashouts = append(cashouts, "打四个字没发送")
		return cashouts
	case 23:
		cashouts = append(cashouts, "砂锅灶是凉的——母亲停止煎药的那个早晨")
		cashouts = append(cashouts, "把药方折好放进手机壳里")
		return cashouts
	case 24:
		cashouts = append(cashouts, "'我什么都不知道'——不是指责是陈述")
		cashouts = append(cashouts, "'你哪怕问过我一次呢'——方向盘前一个人")
		return cashouts
	case 25:
		cashouts = append(cashouts, "右手按左胸口——最后一次")
		cashouts = append(cashouts, "两个少年不是江辞和宋晚——世界在往前走了")
		return cashouts
	}

	// Generic: use KeyDetails that are clearly action-based
	for _, detail := range ch.KeyDetails {
		if isActionDetail(detail) && len(cashouts) < 2 {
			cashouts = append(cashouts, detail)
		}
	}
	if len(cashouts) == 0 && ch.EmotionalTarget != "" {
		cashouts = append(cashouts, ch.EmotionalTarget)
	}
	if len(cashouts) > 2 {
		cashouts = cashouts[:2]
	}
	return cashouts
}

func isActionDetail(detail string) bool {
	actionIndicators := []string{"递", "碰", "看", "关", "走", "坐", "站", "拆", "擦", "按", "打", "翻", "跑", "闻", "合"}
	for _, ai := range actionIndicators {
		if len(detail) > 0 && strings.Contains(detail, ai) {
			return true
		}
	}
	return false
}

func inferRequiredActionEvidence(ch ChapterDef) []string {
	evidence := make([]string, 0, 3)

	// Extract actions from KeyDetails that are concrete physical actions
	for _, detail := range ch.KeyDetails {
		if isActionDetail(detail) && len(evidence) < 3 {
			evidence = append(evidence, detail)
		}
	}
	return evidence
}

func inferObjectAgenda(ch ChapterDef, contract StoryContract) []IntentObjectAgenda {
	agendas := make([]IntentObjectAgenda, 0, 2)

	canonicalObjects := map[string]string{
		"保温杯":  "life_object",
		"黑色歪骨伞": "life_object",
		"砂锅":    "life_object",
		"日记本":  "life_object",
		"信与药方": "life_object",
		"药盒":    "life_object",
	}

	// Stage progression by volume
	stageByVolume := map[int]string{
		1: "relationship_object",
		2: "echo_object",
		3: "echo_object",
	}

	for _, obj := range contract.RelevantObjects {
		baseStage := canonicalObjects[obj.Name]
		if baseStage == "" {
			baseStage = "life_object"
		}

		targetStage := "relationship_object"
		if st, ok := stageByVolume[ch.VolumeNum]; ok {
			targetStage = st
		}

		// Special cases
		if ch.Number == 22 && obj.Name == "保温杯" {
			targetStage = "world_echo_object"
		}
		if obj.LastSeenChapter == ch.Number && ch.Number >= 22 {
			targetStage = "closure_object"
		}

		whyNow := fmt.Sprintf("%s从%s向%s转变", obj.Name, baseStage, targetStage)
		if obj.Description != "" {
			whyNow = obj.Description
		}

		agendas = append(agendas, IntentObjectAgenda{
			Name:         obj.Name,
			CurrentStage: baseStage,
			TargetStage:  targetStage,
			WhyNow:       whyNow,
		})
	}

	if len(agendas) > 2 {
		agendas = agendas[:2]
	}
	return agendas
}

func inferMotifAgenda(ch ChapterDef) []IntentMotifAgenda {
	agendas := make([]IntentMotifAgenda, 0, 2)

	// ScentLevel-driven motif role
	currentRole := "atmosphere"
	targetRole := "atmosphere"

	switch {
	case ch.ScentLevel >= 0.8:
		targetRole = "body_memory"
	case ch.ScentLevel >= 0.5:
		targetRole = "relation_proxy"
	case ch.ScentLevel > 0:
		targetRole = "atmosphere"
	default:
		targetRole = "absence_marker"
	}

	switch ch.Number {
	case 1, 3:
		currentRole = "atmosphere"
		targetRole = "body_memory"
	case 6, 8:
		currentRole = "body_memory"
		targetRole = "absence_marker"
	case 22:
		currentRole = "absence_marker"
		targetRole = "world_echo"
	}

	agendas = append(agendas, IntentMotifAgenda{
		Motif:       "中药味",
		CurrentRole: currentRole,
		TargetRole:  targetRole,
		WhyNow:      fmt.Sprintf("药味浓度 %.0f%%，章责=%s", ch.ScentLevel*100, beatTypeToLabel(ch.BeatType)),
	})

	if len(agendas) > 2 {
		agendas = agendas[:2]
	}
	return agendas
}

func inferForbiddenExplanations(ch ChapterDef, contract StoryContract) []string {
	forbidden := make([]string, 0, 3)

	forbidden = append(forbidden, ch.Constraints...)

	// Domain-level defaults based on main threads
	primary, _ := inferThreads(ch, contract)
	switch primary {
	case "江辞的退缩":
		forbidden = append(forbidden, "不能直接写江辞因为怕拖慢她所以沉默")
	case "宋晚的不追问":
		forbidden = append(forbidden, "不能直接写宋晚意识到自己一直在等他")
	case "药味联结":
		forbidden = append(forbidden, "不能把药味写成全知叙述者的分析对象")
	}

	if len(forbidden) > 3 {
		forbidden = forbidden[:3]
	}
	return forbidden
}

func inferDefaultRevisionFocus(ch ChapterDef) []string {
	focus := make([]string, 0, 2)

	switch ch.BeatType {
	case "meeting", "resonance", "warmth":
		focus = append(focus, "strengthen_action_evidence")
	case "first_retreat", "second_retreat", "decisive_miss", "pretend_normal":
		focus = append(focus, "tighten_reader_visible_closure")
	case "undercurrent":
		focus = append(focus, "cash_out_motif")
	case "separate_lives":
		focus = append(focus, "strengthen_action_evidence")
	case "look_back", "release":
		focus = append(focus, "reduce_explanation")
	default:
		focus = append(focus, "strengthen_action_evidence")
	}

	return focus
}

func beatTypeToLabel(bt string) string {
	switch bt {
	case "meeting":
		return "建立"
	case "resonance", "warmth":
		return "加深"
	case "undercurrent":
		return "暗流"
	case "first_retreat":
		return "初次退缩"
	case "second_retreat", "decisive_miss":
		return "确认退缩"
	case "look_back":
		return "回望"
	case "release":
		return "释放"
	default:
		return "推进"
	}
}