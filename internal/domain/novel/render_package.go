package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/domain/novel/adapter"
)

const zhongyaoweiWorldID = "zhongyaowei_world"

const MAX_PROMPT_TOKENS = 96000

type promptPriority int

const (
	priorityCritical promptPriority = iota
	priorityHigh
	priorityMedium
	priorityLow
)

type promptSection struct {
	name     string
	content  string
	priority promptPriority
}

// estimateTokens returns a rough token count for mixed Chinese/English text.
// Chinese chars: ~1 token per 1.5 chars; ASCII: ~1 token per 4 chars.
func estimateTokens(text string) int {
	var chinese, ascii, other int
	for _, r := range text {
		if r >= 0x4e00 && r <= 0x9fff {
			chinese++
		} else if r < 128 {
			ascii++
		} else {
			other++
		}
	}
	return chinese*2/3 + ascii/4 + other/2
}

// truncateToTokenBudget truncates text to fit within maxTokens using binary search.
func truncateToTokenBudget(text string, maxTokens int) string {
	runes := []rune(text)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if estimateTokens(string(runes[:mid])) <= maxTokens {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo >= len(runes) {
		return text
	}
	return string(runes[:lo]) + "\n[本节因 Token 预算限制已截断，剩余内容已省略]\n"
}

// StoryContract is the executable story boundary for one chapter.
// It is derived from existing chapter, seeder, and world-engine fixtures rather
// than maintained as a fourth source of truth.
type StoryContract struct {
	WorldID          string
	Title            string
	Mainline         string
	VolumeGoal       string
	ChapterGoal      string
	WordTarget       int
	MustHitBeats     []string
	ForbiddenMoves   []string
	ActiveThreads    []PlotThread
	RelevantObjects  []Object
	RelevantGoals    []NarrativeGoal
	WorldRules       []string
	NeverRevealFacts []string
}

// WorldStateSnapshot is the chapter-time view of the world that must travel
// through the Odyssey pipeline as a first-class input.
type WorldStateSnapshot struct {
	WorldID              string
	Chapter              int
	POVCharacterIDs      []string
	KnownFacts           []string
	ForbiddenFacts       []adapter.ForbiddenFact
	RecentUnderwater     []string
	CharacterStates      []Character
	OpenPlotThreads      []PlotThread
	RelevantObjects      []Object
	OpenConsequences     []string
	EventLogTail         []string
	WorldInitialized     bool
	InitializationIssues []string
	// T2: Pre-generation constraint injections from world rules engine
	WorldRulesConstraints []string
	// T4: Reader knowledge curve snapshot
	ReaderKnowledge *ReaderKnowledgeSnapshot
}

// ChapterRenderPackage is the only object the renderer should need in order
// to turn a world slice into chapter prose.
type ChapterRenderPackage struct {
	Chapter             ChapterDef
	Contract            StoryContract
	Snapshot            WorldStateSnapshot
	IntentPlan          ChapterIntentPlan   // P6: chapter-level narrative intent (deterministic, pre-generation)
	CharacterPairs      []CharacterPair
	PreviousSummary     string
	PreviousText        string
	DramaticIrony       string
	FeedbackPrompt      string // P2: latest-round correction prompt (no history accumulation)
	FlashbackCandidates string // P3: flashback candidates from World Engine
	DreamContext        string // P3: dream tick context (memory risk, NPC lifecycle, narrative beats)
}

func BuildStoryContract(ch ChapterDef) StoryContract {
	contract := StoryContract{
		WorldID:        zhongyaoweiWorldID,
		Title:          "病怏怏的中药味",
		Mainline:       "药味联结 -> 退缩 -> 错过 -> 回响 -> 闭合",
		ChapterGoal:    ch.EmotionalTarget,
		WordTarget:     ch.WordTarget,
		MustHitBeats:   append([]string(nil), ch.KeyDetails...),
		ForbiddenMoves: append([]string(nil), ch.Constraints...),
		WorldRules: []string{
			"小说正文只是世界状态的只读 View，不能凭空改写客观历史。",
			"角色只能知道自己有渠道知道的事实，不能共享作者或读者的上帝视角。",
			"水下事件必须支撑水面行为，但正文不直接解释所有水下动机。",
			"角色显著行为必须能追溯到既有信念、记忆、关系或前序事件。",
			"药味是核心感官系统，药味浓度是亲密度和距离变化的代理变量。",
		},
		NeverRevealFacts: []string{
			"铁盒子内容永不揭示",
			"日记第5章划掉的字永不揭示",
			"米兰保温杯的主人永不揭示",
		},
	}

	for _, goal := range NarrativeGoals() {
		if ch.Number >= goal.TargetWindowStart && ch.Number <= goal.TargetWindowEnd {
			contract.RelevantGoals = append(contract.RelevantGoals, goal)
			if goal.Title == ch.Volume {
				contract.VolumeGoal = goal.Description
			}
		}
	}
	if contract.VolumeGoal == "" {
		contract.VolumeGoal = volumeGoalForChapter(ch.Number)
	}

	threadsByTitle := seedPlotThreadMap()
	for _, thread := range ch.PlotThreads {
		if seeded, ok := threadsByTitle[thread.Title]; ok {
			seeded.Status = thread.Status
			contract.ActiveThreads = append(contract.ActiveThreads, seeded)
			continue
		}
		contract.ActiveThreads = append(contract.ActiveThreads, PlotThread{
			Title: thread.Title, Status: thread.Status, IntroducedChapter: ch.Number,
		})
	}

	objectsByName := seedObjectMap()
	for _, obj := range ch.Objects {
		if seeded, ok := objectsByName[obj.Name]; ok {
			contract.RelevantObjects = append(contract.RelevantObjects, seeded)
		}
	}

	return contract
}

func (p *Plugin) buildWorldStateSnapshot(chapterNum int) WorldStateSnapshot {
	// Prefer World Engine snapshot when available.
	if weSnap, _ := p.queryWorldStateSnapshot(context.Background(), chapterNum); weSnap != nil {
		if len(weSnap.CharacterStates) == 0 {
			weSnap.CharacterStates = charactersForChapter(chapterNum)
		}
		if len(weSnap.OpenPlotThreads) == 0 {
			weSnap.OpenPlotThreads = openPlotThreadsForChapter(chapterNum)
		}
		if len(weSnap.RelevantObjects) == 0 {
			weSnap.RelevantObjects = objectsForChapter(chapterNum)
		}
		if len(weSnap.OpenConsequences) == 0 {
			weSnap.OpenConsequences = openConsequencesForChapter(chapterNum)
		}
		// T2: Compute world rules constraints from World Engine data
		povIDs := p.povForChapter(chapterNum)
		p.computeWorldRulesConstraints(chapterNum, povIDs, weSnap)
		// T4: Compute reader knowledge if not already populated
		if weSnap.ReaderKnowledge == nil {
			weSnap.ReaderKnowledge = p.buildReaderKnowledgeSnapshot(chapterNum, povIDs)
		}
		return *weSnap
	}

	// Fallback: seeder-derived logic when World Engine is unavailable.
	povIDs := p.povForChapter(chapterNum)
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          chapterNum,
		POVCharacterIDs:  povIDs,
		RecentUnderwater: append([]string(nil), p.underwaterEventDescs...),
	}

	snapshot.CharacterStates = charactersForChapter(chapterNum)
	snapshot.OpenPlotThreads = openPlotThreadsForChapter(chapterNum)
	snapshot.RelevantObjects = objectsForChapter(chapterNum)
	snapshot.OpenConsequences = openConsequencesForChapter(chapterNum)

	for _, cid := range snapshot.POVCharacterIDs {
		for _, fact := range knownFactsForCharacterID(cid) {
			if !factVisibleToReaderByChapter(fact, chapterNum) {
				continue
			}
			if !containsString(snapshot.KnownFacts, fact) {
				snapshot.KnownFacts = append(snapshot.KnownFacts, fact)
			}
		}
	}

	// T2: Compute world rules constraints inline (mirrors world_rules.py)
	p.computeWorldRulesConstraints(chapterNum, povIDs, &snapshot)

	// T4: Compute reader knowledge snapshot
	snapshot.ReaderKnowledge = p.buildReaderKnowledgeSnapshot(chapterNum, povIDs)

	if len(snapshot.RecentUnderwater) == 0 {
		snapshot.InitializationIssues = append(snapshot.InitializationIssues, "no underwater events available for this chapter window")
	}
	if chapterNum == 1 && len(snapshot.CharacterStates) == 0 {
		snapshot.InitializationIssues = append(snapshot.InitializationIssues, "chapter has no character state")
	}
	snapshot.WorldInitialized = len(snapshot.InitializationIssues) == 0
	return snapshot
}

func (p *Plugin) buildChapterRenderPackage(n int, summaries string) ChapterRenderPackage {
	var ch ChapterDef
	if len(p.chaptersDef) > 0 && n > 0 && n <= len(p.chaptersDef) {
		ch = p.chaptersDef[n-1]
	} else {
		ch = ChapterDef{
			Number: n, Title: fmt.Sprintf("第%d章", n), POV: "",
			WordTarget: p.WordsPerBatch,
			KeyDetails: []string{fmt.Sprintf("写出第%d章正文", n)},
		}
	}

	pkg := ChapterRenderPackage{
		Chapter:         ch,
		Contract:        BuildStoryContract(ch),
		Snapshot:        p.buildWorldStateSnapshot(n),
		CharacterPairs:  DefaultCharacterPairs(),
		PreviousSummary: summaries,
		PreviousText:    p.previousChapterContextText(n),
	}

	// 计算戏剧反讽
	if len(p.chaptersDef) > 0 && n > 0 && n <= len(p.chaptersDef) {
		povIDs := []string{ch.POV}
		if snap := p.buildReaderKnowledgeSnapshot(n, povIDs); snap != nil && !snap.isEmpty() {
			pkg.DramaticIrony = buildDramaticIronySection(snap)
		}
	}

	// P6: Build ChapterIntentPlan from contract + snapshot + chapter definition
	pkg.IntentPlan = BuildChapterIntentPlan(ch, pkg.Contract, pkg.Snapshot, summaries)

	return pkg
}

func (pkg ChapterRenderPackage) Prompt() string {
	var b strings.Builder
	usedTokens := 0

	sections := pkg.buildPromptSections()
	for _, sec := range sections {
		if sec.content == "" {
			continue
		}
		secTokens := estimateTokens(sec.content)

		if usedTokens+secTokens <= MAX_PROMPT_TOKENS {
			b.WriteString(sec.content)
			usedTokens += secTokens
			continue
		}

		switch sec.priority {
		case priorityCritical:
			b.WriteString(sec.content)
			usedTokens += secTokens
		case priorityHigh:
			remaining := MAX_PROMPT_TOKENS - usedTokens
			if remaining > 100 {
				truncated := truncateToTokenBudget(sec.content, remaining)
				b.WriteString(truncated)
				usedTokens = MAX_PROMPT_TOKENS
			}
		case priorityMedium:
			remaining := MAX_PROMPT_TOKENS - usedTokens
			if remaining > 50 {
				truncated := truncateToTokenBudget(sec.content, remaining)
				b.WriteString(truncated)
				usedTokens = MAX_PROMPT_TOKENS
			}
		case priorityLow:
			// skip entirely when over budget
		}
	}

	return b.String()
}

// buildPromptSections constructs each prompt section independently with a
// priority tag. Sections are returned in the original document order so the
// output is identical to the prior implementation when under the token budget.
func (pkg ChapterRenderPackage) buildPromptSections() []promptSection {
	var sections []promptSection

	// CRITICAL: Chapter definition
	sections = append(sections, promptSection{
		name: "ChapterPrompt", content: BuildChapterPrompt(pkg.Chapter), priority: priorityCritical,
	})

	// CRITICAL: Word target injection
	if pkg.Contract.WordTarget > 0 {
		sections = append(sections, promptSection{
			name: "WordTarget", content: fmt.Sprintf("\n=== 字数目标 ===\n本章目标字数：%d字\n", pkg.Contract.WordTarget), priority: priorityCritical,
		})
	}

	// CRITICAL: BeatType + MonoNoAware (T3 — 情感节拍与物哀)
	beatMonoContent := buildBeatTypeMonoNoAwareSection(pkg)
	if beatMonoContent != "" {
		sections = append(sections, promptSection{
			name: "BeatTypeMonoNoAware", content: beatMonoContent, priority: priorityCritical,
		})
	}

	// MEDIUM: 前文提要
	if pkg.PreviousSummary != "" {
		var sb strings.Builder
		sb.WriteString("\n=== 前文提要 ===\n")
		sb.WriteString(pkg.PreviousSummary)
		sb.WriteString("\n")
		sections = append(sections, promptSection{
			name: "PreviousSummary", content: sb.String(), priority: priorityMedium,
		})
	}

	// LOW: 前文正文
	if pkg.PreviousText != "" {
		sections = append(sections, promptSection{
			name: "PreviousText", content: pkg.PreviousText, priority: priorityMedium,
		})
	}

	// MEDIUM: 戏剧反讽
	if pkg.DramaticIrony != "" {
		sections = append(sections, promptSection{
			name: "DramaticIrony", content: pkg.DramaticIrony, priority: priorityMedium,
		})
	}

	// CRITICAL: StoryContract core (header + world info + world rules + never reveal)
	var contractBuilder strings.Builder
	contractBuilder.WriteString("\n=== StoryContract：主线与世界规则 ===\n")
	contractBuilder.WriteString(fmt.Sprintf("- 世界：%s\n", pkg.Contract.Title))
	contractBuilder.WriteString(fmt.Sprintf("- 主线：%s\n", pkg.Contract.Mainline))
	if pkg.Contract.VolumeGoal != "" {
		contractBuilder.WriteString(fmt.Sprintf("- 卷目标：%s\n", pkg.Contract.VolumeGoal))
	}
	if pkg.Contract.ChapterGoal != "" {
		contractBuilder.WriteString(fmt.Sprintf("- 本章目标：%s\n", pkg.Contract.ChapterGoal))
	}
	writeBulletSection(&contractBuilder, "世界规则", pkg.Contract.WorldRules)
	writeBulletSection(&contractBuilder, "永不揭示", pkg.Contract.NeverRevealFacts)
	sections = append(sections, promptSection{
		name: "StoryContractCore", content: contractBuilder.String(), priority: priorityCritical,
	})

	// CRITICAL: ChapterIntentPlan — what this chapter must accomplish
	intentContent := buildIntentPlanSection(pkg)
	if intentContent != "" {
		sections = append(sections, promptSection{
			name: "ChapterIntentPlan", content: intentContent, priority: priorityCritical,
		})
	}

	// MEDIUM: ActiveThreads
	if len(pkg.Contract.ActiveThreads) > 0 {
		var sb strings.Builder
		sb.WriteString("\n当前情节线状态：\n")
		for _, thread := range pkg.Contract.ActiveThreads {
			sb.WriteString(fmt.Sprintf("- %s：%s。%s\n", thread.Title, statusLabel(thread.Status), thread.Description))
		}
		sections = append(sections, promptSection{
			name: "ActiveThreads", content: sb.String(), priority: priorityMedium,
		})
	}

	// MEDIUM: RelevantGoals
	if len(pkg.Contract.RelevantGoals) > 0 {
		var sb strings.Builder
		sb.WriteString("\n相关叙事目标：\n")
		for _, goal := range pkg.Contract.RelevantGoals {
			sb.WriteString(fmt.Sprintf("- %s：%s\n", goal.Title, goal.Description))
		}
		sections = append(sections, promptSection{
			name: "RelevantGoals", content: sb.String(), priority: priorityMedium,
		})
	}

	// MEDIUM: RelevantObjects
	if len(pkg.Contract.RelevantObjects) > 0 {
		var sb strings.Builder
		sb.WriteString("\n相关物件轨迹：\n")
		for _, obj := range pkg.Contract.RelevantObjects {
			sb.WriteString(fmt.Sprintf("- %s：%s；状态=%s；意义=%s\n", obj.Name, obj.Description, obj.Status, obj.Significance))
		}
		sections = append(sections, promptSection{
			name: "RelevantObjects", content: sb.String(), priority: priorityMedium,
		})
	}

	// MEDIUM: WorldStateSnapshot header + initialization issues
	var snapshotHeader strings.Builder
	snapshotHeader.WriteString("\n=== WorldStateSnapshot：本章世界快照 ===\n")
	if len(pkg.Snapshot.InitializationIssues) > 0 {
		snapshotHeader.WriteString("初始化告警：\n")
		for _, issue := range pkg.Snapshot.InitializationIssues {
			snapshotHeader.WriteString(fmt.Sprintf("- %s\n", issue))
		}
	}
	sections = append(sections, promptSection{
		name: "WorldStateHeader", content: snapshotHeader.String(), priority: priorityMedium,
	})

	// MEDIUM: RelationshipBidirectional (T5 — 关系图双向感知)
	relContent := buildRelationshipBidirectionalSection(pkg)
	if relContent != "" {
		sections = append(sections, promptSection{
			name: "RelationshipBidirectional", content: relContent, priority: priorityMedium,
		})
	}

	// MEDIUM: 角色双向感知 (T6 — meta-belief injection)
	bidirContent := buildBidirectionalSection(pkg.CharacterPairs)
	if bidirContent != "" {
		sections = append(sections, promptSection{
			name: "BidirectionalPerception", content: bidirContent, priority: priorityMedium,
		})
	}

	// LOW: CharacterStates details
	if len(pkg.Snapshot.CharacterStates) > 0 {
		var sb strings.Builder
		sb.WriteString("角色当前状态：\n")
		for _, ch := range pkg.Snapshot.CharacterStates {
			sb.WriteString(fmt.Sprintf("- %s：mood=%s；beliefs=%s；goals=%s\n",
				ch.Name, ch.Mood, compactBeliefs(ch.Beliefs), strings.Join(ch.Goals, " / ")))
		}
		sections = append(sections, promptSection{
			name: "CharacterStates", content: sb.String(), priority: priorityLow,
		})
	}

	// HIGH: KnownFacts
	var knownFactsBuilder strings.Builder
	writeBulletSection(&knownFactsBuilder, "POV 已知事实", pkg.Snapshot.KnownFacts)
	if knownFactsBuilder.Len() > 0 {
		sections = append(sections, promptSection{
			name: "KnownFacts", content: knownFactsBuilder.String(), priority: priorityHigh,
		})
	}

	// HIGH: ForbiddenFacts
	if len(pkg.Snapshot.ForbiddenFacts) > 0 {
		var sb strings.Builder
		sb.WriteString("\nPOV 禁止知道/禁止直写事实：\n")
		for _, fact := range pkg.Snapshot.ForbiddenFacts {
			sb.WriteString(fmt.Sprintf("- [%s] %s\n", fact.Sensitivity, fact.Statement))
		}
		sections = append(sections, promptSection{
			name: "ForbiddenFacts", content: sb.String(), priority: priorityHigh,
		})
	}

	// HIGH: ReaderKnowledgeCurve (T4 — 读者知识曲线，SLOT E)
	readerKnowledgeContent := buildReaderKnowledgeSection(pkg)
	if readerKnowledgeContent != "" {
		sections = append(sections, promptSection{
			name: "ReaderKnowledgeCurve", content: readerKnowledgeContent, priority: priorityHigh,
		})
	}

	// MEDIUM: 水下世界（作者应知晓但不直接写入正文的背景）
	if len(pkg.Snapshot.RecentUnderwater) > 0 {
		var underwaterBuilder strings.Builder
		underwaterBuilder.WriteString("\n=== 水下世界（作者应知晓但不直接写入正文的背景） ===\n")
		for _, event := range pkg.Snapshot.RecentUnderwater {
			if strings.TrimSpace(event) == "" {
				continue
			}
			underwaterBuilder.WriteString(fmt.Sprintf("- %s\n", event))
		}
		sections = append(sections, promptSection{
			name: "UnderwaterEvents", content: underwaterBuilder.String(), priority: priorityMedium,
		})
	}

	// LOW: OpenConsequences
	var consequencesBuilder strings.Builder
	writeBulletSection(&consequencesBuilder, "未闭合后果", pkg.Snapshot.OpenConsequences)
	if consequencesBuilder.Len() > 0 {
		sections = append(sections, promptSection{
			name: "OpenConsequences", content: consequencesBuilder.String(), priority: priorityLow,
		})
	}

	// CRITICAL: 渲染指令
	var renderBuilder strings.Builder
	renderBuilder.WriteString("\n=== 渲染指令 ===\n")
	renderBuilder.WriteString("- 只写读者能看到的水面内容；水下动机通过动作、距离、沉默、物件和气味留下痕迹。\n")
	renderBuilder.WriteString("- 不要把水下摘要改写成解释性旁白，不要替非 POV 角色直接剖白。\n")
	renderBuilder.WriteString("- 若正文需要显著行为，必须能在 StoryContract 或 WorldStateSnapshot 中找到根因。\n")
	sections = append(sections, promptSection{
		name: "RenderInstructions", content: renderBuilder.String(), priority: priorityCritical,
	})

	// HIGH: NPC时间线
	npcTimeline := buildNPCTimelineSection(pkg)
	if npcTimeline != "" {
		sections = append(sections, promptSection{
			name: "NPCTimeline", content: npcTimeline, priority: priorityHigh,
		})
	}

	// HIGH: 因果上下文
	causalSection := buildCausalContextSection(pkg)
	if causalSection != "" {
		sections = append(sections, promptSection{
			name: "CausalContext", content: causalSection, priority: priorityHigh,
		})
	}

	// MEDIUM: 世界规则提醒
	rulesSection := buildWorldRulesSection(pkg)
	if rulesSection != "" {
		sections = append(sections, promptSection{
			name: "WorldRulesReminder", content: rulesSection, priority: priorityMedium,
		})
	}

	// LOW: 躯体标记（仅当有数据时注入）
	somaticContent := buildSomaticMarkerSection()
	if somaticContent != "" {
		sections = append(sections, promptSection{
			name: "SomaticMarkers", content: somaticContent, priority: priorityLow,
		})
	}

	// CRITICAL: WorldRulesConstraint (T2 — 世界规则约束注入，SLOT G)
	constraintContent := buildWorldRulesConstraintSection(pkg)
	if constraintContent != "" {
		sections = append(sections, promptSection{
			name: "WorldRulesConstraint", content: constraintContent, priority: priorityCritical,
		})
	}

	// CRITICAL: Feedback prompt (P2 — 校验→注入反馈回路)
	// Only the most recent round's feedback is injected; history is NOT accumulated
	// to prevent prompt bloat across retry rounds.
	if pkg.FeedbackPrompt != "" {
		sections = append(sections, promptSection{
			name: "FeedbackPrompt", content: pkg.FeedbackPrompt, priority: priorityCritical,
		})
	}

	// MEDIUM: 闪回候选 (P3 — flashback candidates from World Engine)
	if pkg.FlashbackCandidates != "" {
		var sb strings.Builder
		sb.WriteString("\n=== 闪回候选（可选的回忆/闪回素材）===\n")
		sb.WriteString(pkg.FlashbackCandidates)
		sb.WriteString("\n")
		sections = append(sections, promptSection{
			name: "FlashbackCandidates", content: sb.String(), priority: priorityMedium,
		})
	}

	// MEDIUM: Dream Context (P3 — memory risk, NPC lifecycle, narrative beats)
	dreamSection := buildDreamContextSection(pkg)
	if dreamSection != "" {
		sections = append(sections, promptSection{
			name: "DreamContext", content: dreamSection, priority: priorityMedium,
		})
	}

	return sections
}

// buildNPCTimelineSection formats non-POV character experiences from the
// WorldStateSnapshot EventLogTail as a bullet list. Only underwater events
// (npc_decision, environment_delta, memory_update, consequence_opened) that
// don't involve POV characters are included.
func buildNPCTimelineSection(pkg ChapterRenderPackage) string {
	events := pkg.Snapshot.EventLogTail
	if len(events) == 0 {
		return ""
	}

	povIDs := pkg.Snapshot.POVCharacterIDs
	povNameSet := make(map[string]bool)
	idToName := map[string]string{
		"song_wan": "宋晚", "jiang_ci": "江辞", "su_nianbei": "苏念北",
	}
	for _, id := range povIDs {
		if name, ok := idToName[id]; ok {
			povNameSet[name] = true
		}
	}

	underwaterTypes := []string{"npc_decision", "environment_delta", "memory_update", "consequence_opened"}
	var npcEvents []string
	for _, evt := range events {
		isUnderwater := false
		for _, t := range underwaterTypes {
			if strings.Contains(evt, t) {
				isUnderwater = true
				break
			}
		}
		if !isUnderwater {
			continue
		}
		isPOV := false
		for name := range povNameSet {
			if strings.Contains(evt, name) {
				isPOV = true
				break
			}
		}
		if !isPOV {
			npcEvents = append(npcEvents, evt)
		}
	}
	if len(npcEvents) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n=== NPC 时间线（非POV角色在本章时间窗内的经历） ===\n")
	for _, evt := range npcEvents {
		b.WriteString(fmt.Sprintf("- %s\n", evt))
	}
	return b.String()
}

// buildCausalContextSection formats active causal chains relevant to this chapter.
// Each chain is formatted as "事件A → 事件B → 事件C" with brief summaries.
func buildCausalContextSection(pkg ChapterRenderPackage) string {
	threads := pkg.Snapshot.OpenPlotThreads
	if len(threads) == 0 {
		threads = pkg.Contract.ActiveThreads
	}
	if len(threads) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n=== 因果上下文（本章活跃的因果链） ===\n")

	// Sort threads by introduced chapter so earlier chains appear first.
	// Build a causal chain visualization: simply list threads in order with arrows.
	displayed := 0
	for i, thread := range threads {
		if thread.Status == "resolved" {
			continue // skip resolved chains
		}
		desc := thread.Description
		runes := []rune(desc)
		if len(runes) > 80 {
			desc = string(runes[:80]) + "…"
		}
		if displayed > 0 && i > 0 {
			b.WriteString("  ↓\n")
		}
		b.WriteString(fmt.Sprintf("【%s】%s → %s\n", statusLabel(thread.Status), thread.Title, desc))
		displayed++
	}
	if displayed == 0 {
		return ""
	}
	return b.String()
}

// buildWorldRulesSection shows the 5 world rules with a criticality annotation
// based on the chapter's characteristics (scent level, POV, etc.).
func buildWorldRulesSection(pkg ChapterRenderPackage) string {
	rules := pkg.Contract.WorldRules
	if len(rules) == 0 {
		return ""
	}

	ch := pkg.Chapter
	criticalities := make([]string, len(rules))
	for i := range rules {
		criticalities[i] = ruleCriticality(i, ch)
	}

	var b strings.Builder
	b.WriteString("\n=== 世界规则提醒 ===\n")
	for i, rule := range rules {
		b.WriteString(fmt.Sprintf("- [%s] %s\n", criticalities[i], rule))
	}
	return b.String()
}

// ruleCriticality returns a criticality tag for a world rule based on chapter context.
func ruleCriticality(ruleIndex int, ch ChapterDef) string {
	switch ruleIndex {
	case 0: // 只读 View — always critical
		return "关键"
	case 1: // 认知边界 — critical when chapter has POV
		if ch.POV != "" {
			return "关键"
		}
		return "重要"
	case 2: // 水下支撑水面 — always important for consistency
		return "关键"
	case 3: // 行为追溯信念 — important for character development chapters
		if len(ch.Characters) > 0 {
			return "关键"
		}
		return "重要"
	case 4: // 药味核心感官 — critical when scent level is significant
		if ch.ScentLevel >= 0.5 {
			return "关键"
		}
		return "参考"
	default:
		return "参考"
	}
}

// buildBidirectionalSection formats meta-belief prompt content for bidirectional
// perception injection. Each meta-belief is rendered as "A → B：他认为/她认为..."
func buildBidirectionalSection(pairs []CharacterPair) string {
	if len(pairs) == 0 {
		return ""
	}
	pronoun := func(name string) string {
		switch name {
		case "江辞", "苏念北":
			return "他"
		case "宋晚":
			return "她"
		default:
			return "ta"
		}
	}
	var b strings.Builder
	b.WriteString("\n=== 角色双向感知 ===\n")
	for _, pair := range pairs {
		for _, mb := range pair.MetaBeliefs {
			b.WriteString(fmt.Sprintf("%s → %s：%s觉得%s（准确度%.0f%%）\n",
				mb.BelieverID, mb.TargetID, pronoun(mb.BelieverID), mb.Content, mb.Accuracy*100))
		}
	}
	b.WriteString("写作约束：角色只能基于自己已有的 meta-belief 行事。当 accuracy 低于 0.30 时，")
	b.WriteString("该角色的行为应显示出对对方内心世界的错误判断——不点破、以沉默或侧面行为呈现。\n")
	return b.String()
}

func writeBulletSection(b *strings.Builder, title string, values []string) {
	if len(values) == 0 {
		return
	}
	b.WriteString("\n")
	b.WriteString(title)
	b.WriteString("：\n")
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		b.WriteString("- ")
		b.WriteString(value)
		b.WriteString("\n")
	}
}

func (p *Plugin) previousChapterContextText(n int) string {
	if n <= 1 || len(p.chapters) < n-1 {
		return ""
	}
	return p.buildPreviousChapterContext(n)
}

func seedPlotThreadMap() map[string]PlotThread {
	result := make(map[string]PlotThread)
	for _, write := range seedPlotThreads() {
		thread, err := ParsePlotThread(write.Payload)
		if err == nil {
			result[thread.Title] = thread
		}
	}
	return result
}

func seedObjectMap() map[string]Object {
	result := make(map[string]Object)
	for _, write := range seedObjects() {
		obj, err := ParseObject(write.Payload)
		if err == nil {
			result[obj.Name] = obj
		}
	}
	return result
}

func seedCharacterMap() map[string]Character {
	result := make(map[string]Character)
	for _, write := range seedCharacters() {
		character, err := ParseCharacter(write.Payload)
		if err == nil {
			result[character.Name] = character
		}
	}
	return result
}

func charactersForChapter(chapterNum int) []Character {
	if chapterNum < 1 || chapterNum > len(AllChapters) {
		return nil
	}
	seeded := seedCharacterMap()
	var result []Character
	for _, cc := range AllChapters[chapterNum-1].Characters {
		character, ok := seeded[cc.Name]
		if !ok {
			character = Character{Name: cc.Name, Role: "chapter character"}
		}
		character.Mood = cc.State
		character.LastActiveChapter = chapterNum
		result = append(result, character)
	}
	return result
}

func openPlotThreadsForChapter(chapterNum int) []PlotThread {
	threads := seedPlotThreadMap()
	var result []PlotThread
	for _, thread := range threads {
		if thread.IntroducedChapter <= chapterNum && (thread.ResolvedChapter == 0 || thread.ResolvedChapter >= chapterNum) {
			result = append(result, thread)
		}
	}
	return result
}

func objectsForChapter(chapterNum int) []Object {
	objects := seedObjectMap()
	var result []Object
	for _, obj := range objects {
		if obj.FirstAppearedChapter <= chapterNum && (obj.LastSeenChapter == 0 || obj.LastSeenChapter >= chapterNum) {
			result = append(result, obj)
		}
	}
	return result
}

func openConsequencesForChapter(chapterNum int) []string {
	var result []string
	for _, thread := range openPlotThreadsForChapter(chapterNum) {
		result = append(result, fmt.Sprintf("%s 尚未闭合，预期第%d章闭合", thread.Title, thread.ResolvedChapter))
	}
	return result
}

func knownFactsForCharacterID(characterID string) []string {
	idToName := map[string]string{
		"song_wan":     "宋晚",
		"jiang_ci":     "江辞",
		"su_nianbei":   "苏念北",
		"jiang_mother": "江辞母亲",
		"song_mother":  "李素云",
		"song_father":  "宋远志",
		"chen_lin":     "陈凛",
		"zhou_yun":     "周昀",
		"wang_hai":     "王海",
		"lin_xiao":     "林晓",
	}
	name := idToName[characterID]
	if name == "" {
		return nil
	}
	for _, character := range seedCharacterMap() {
		if character.Name == name {
			return append([]string(nil), character.KnownFacts...)
		}
	}
	return nil
}

func volumeGoalForChapter(chapterNum int) string {
	for _, goal := range NarrativeGoals() {
		if chapterNum >= goal.TargetWindowStart && chapterNum <= goal.TargetWindowEnd && strings.HasPrefix(goal.Title, "上卷") {
			return goal.Description
		}
	}
	return ""
}

func compactBeliefs(beliefs []Belief) string {
	if len(beliefs) == 0 {
		return "无显式信念"
	}
	var parts []string
	for _, belief := range beliefs {
		parts = append(parts, fmt.Sprintf("%s(%.2f)", belief.Statement, belief.Strength))
	}
	return strings.Join(parts, " / ")
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// ── Segmented generation helpers ──

// SegmentCount returns how many segments a chapter should be split into
// based on its WordTarget. Chapters with target <= 6000 are generated
// in one pass (1 segment); chapters > 6000 and <= 12000 in 2 segments;
// chapters > 12000 in 3 segments.
func SegmentCount(wordTarget int) int {
	if wordTarget <= 6000 {
		return 1
	}
	if wordTarget <= 12000 {
		return 2
	}
	return 3
}

// WordsPerSegment distributes the total word target evenly across segments,
// giving the first segment any remainder.
func WordsPerSegment(wordTarget, segmentCount int) []int {
	if segmentCount <= 1 {
		return []int{wordTarget}
	}
	base := wordTarget / segmentCount
	remainder := wordTarget % segmentCount
	words := make([]int, segmentCount)
	for i := range words {
		words[i] = base
		if i == 0 {
			words[i] += remainder
		}
	}
	return words
}

// BuildSegmentPrompt appends segment-specific instructions to the base prompt.
// segment is 1-indexed; wordsForSegment is the target word count for this segment.
// prevSegmentEnding is the last ~200 characters of the previous segment, used as an
// explicit anchor to reduce segment drift (repetition, scene rewrite, tone shift).
func (pkg ChapterRenderPackage) BuildSegmentPrompt(basePrompt string, segment, totalSegments, wordsForSegment int, prevSegmentEnding string) string {
	var b strings.Builder
	b.WriteString(basePrompt)

	b.WriteString(fmt.Sprintf("\n\n=== 分段写作指令 ===\n"))
	b.WriteString(fmt.Sprintf("本章「%s」因字数目标较高（%d字），分%d段生成。\n",
		pkg.Chapter.Title, pkg.Contract.WordTarget, totalSegments))
	b.WriteString(fmt.Sprintf("这是第%d段 / 共%d段，本段目标字数：约%d字。\n",
		segment, totalSegments, wordsForSegment))

	// Inject previous segment ending as explicit anchor for continuity
	if segment > 1 && prevSegmentEnding != "" {
		b.WriteString("\n=== 上一段末尾（必须从此处精确承接，不得重复或重写） ===\n")
		b.WriteString(fmt.Sprintf("上一段结尾的原文：\n```\n%s\n```\n", prevSegmentEnding))
		b.WriteString("请从上一段结尾的事件/场景/情绪状态直接继续写，不要重新开头或复述已写内容。\n")
	}

	switch {
	case segment == 1 && totalSegments > 1:
		b.WriteString("请写出本章的开场部分：建立场景、引入角色状态、展开本章的第一个情感节拍。\n")
		b.WriteString("段末可留下自然的叙事钩子（未完成的事件或悬念），以便下一段承接。\n")
	case segment == totalSegments && totalSegments > 1:
		b.WriteString("请写出本章的收尾部分：回收前面展开的情节线，完成本章的情感弧线。\n")
	default:
		b.WriteString("请写出本章的中间部分：推进情节、深化角色互动、发展情感线索。\n")
	}

	b.WriteString(fmt.Sprintf("\n请仅输出本段正文（约%d字），不要添加章节标题或其他标记。\n", wordsForSegment))
	return b.String()
}

// buildDreamContextSection formats DreamContext JSON (memory risk, NPC lifecycle,
// narrative beats) as read-only prompt context. Returns empty string if no data.
func buildDreamContextSection(pkg ChapterRenderPackage) string {
	if pkg.DreamContext == "" {
		return ""
	}

	var dc struct {
		MemoryRisks []struct {
			CharacterName  string `json:"character_name"`
			AtRiskMemories []struct {
				Content    string  `json:"content"`
				Importance float64 `json:"importance"`
				Tick       int     `json:"tick"`
				DecayRate  float64 `json:"decay_rate"`
			} `json:"at_risk_memories"`
			TotalAtRisk int `json:"total_at_risk"`
		} `json:"memory_risks"`
		NPCLifecycleStages map[string]struct {
			CharacterName        string `json:"character_name"`
			Stage                string `json:"stage"`
			LastActiveTick       int    `json:"last_active_tick"`
			TicksSinceLastActive int    `json:"ticks_since_last_active"`
		} `json:"npc_lifecycle_stages"`
		NarrativeBeats []struct {
			BeatType string `json:"beat_type"`
			Message  string `json:"message"`
			Priority string `json:"priority"`
		} `json:"narrative_beats"`
	}
	if err := json.Unmarshal([]byte(pkg.DreamContext), &dc); err != nil {
		return ""
	}

	hasContent := len(dc.MemoryRisks) > 0 || len(dc.NPCLifecycleStages) > 0 || len(dc.NarrativeBeats) > 0
	if !hasContent {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n=== DreamContext：世界引擎叙事维护提示（只读上下文） ===\n")

	// NPC lifecycle stages
	if len(dc.NPCLifecycleStages) > 0 {
		stageMap := map[string][]string{
			"active":   {},
			"seed":     {},
			"decaying": {},
			"retired":  {},
		}
		for cid, info := range dc.NPCLifecycleStages {
			stage := info.Stage
			if _, ok := stageMap[stage]; !ok {
				stage = "seed"
			}
			stageMap[stage] = append(stageMap[stage], cid)
		}
		stageLabels := map[string]string{
			"active": "活跃角色（可重点出场）", "seed": "种子角色（可引入或暗示）",
			"decaying": "退场中角色（减少出场）", "retired": "已退场角色（仅回忆出场）",
		}
		b.WriteString("\n角色叙事生命周期：\n")
		for _, stage := range []string{"active", "seed", "decaying", "retired"} {
			if chars := stageMap[stage]; len(chars) > 0 {
				b.WriteString(fmt.Sprintf("- %s：%s\n", stageLabels[stage], strings.Join(chars, "、")))
			}
		}
	}

	// Memory risks
	if len(dc.MemoryRisks) > 0 {
		b.WriteString("\n角色记忆衰减风险：\n")
		for _, risk := range dc.MemoryRisks {
			if risk.TotalAtRisk == 0 {
				continue
			}
			b.WriteString(fmt.Sprintf("- %s：%d条关键记忆面临衰减\n", risk.CharacterName, risk.TotalAtRisk))
			for i, mem := range risk.AtRiskMemories {
				if i >= 2 {
					b.WriteString(fmt.Sprintf("  … 及其他%d条\n", len(risk.AtRiskMemories)-2))
					break
				}
				b.WriteString(fmt.Sprintf("  · [重要度%.0f%%] %s\n", mem.Importance*100, mem.Content))
			}
			b.WriteString("  提示：可在本章通过角色回忆或对话自然强化这些记忆，以对抗叙事遗忘。\n")
		}
	}

	// Narrative beats
	if len(dc.NarrativeBeats) > 0 {
		b.WriteString("\n叙事节拍建议（仅供参考，不强制遵循）：\n")
		for _, beat := range dc.NarrativeBeats {
			icon := "ℹ"
			switch beat.Priority {
			case "high":
				icon = "◆"
			case "medium":
				icon = "◇"
			default:
				icon = "·"
			}
			b.WriteString(fmt.Sprintf("%s [%s] %s\n", icon, beat.BeatType, beat.Message))
		}
		b.WriteString("以上为世界引擎修辞建议，作者保留完全的创作决定权。\n")
	}

	return b.String()
}

// buildIntentPlanSection renders the ChapterIntentPlan as a concise, actionable
// prompt section. It is execution constraints, not another prose outline.
func buildIntentPlanSection(pkg ChapterRenderPackage) string {
	plan := pkg.IntentPlan
	if plan.ChapterID == "" {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n=== ChapterIntentPlan：本章叙事意图 ===\n")
	b.WriteString(fmt.Sprintf("- 章责（ChapterPurpose）：%s\n", plan.ChapterPurpose))
	b.WriteString(fmt.Sprintf("- 选择理由：%s\n", plan.SceneSelectionReason))

	if plan.PrimaryThread != "" {
		b.WriteString(fmt.Sprintf("- 主线程：%s", plan.PrimaryThread))
		if plan.SecondaryThread != "" {
			b.WriteString(fmt.Sprintf(" / 次线程：%s", plan.SecondaryThread))
		}
		b.WriteString("\n")
	}

	if len(plan.EmotionalCashout) > 0 {
		b.WriteString("- 本章必须兑现动作：\n")
		for _, ec := range plan.EmotionalCashout {
			b.WriteString(fmt.Sprintf("  · %s\n", ec))
		}
	}

	if len(plan.ObjectAgenda) > 0 {
		b.WriteString("- 物件编排：\n")
		for _, oa := range plan.ObjectAgenda {
			b.WriteString(fmt.Sprintf("  · %s：%s → %s（%s）\n", oa.Name, oa.CurrentStage, oa.TargetStage, oa.WhyNow))
		}
	}

	if len(plan.MotifAgenda) > 0 {
		b.WriteString("- 母题编排：\n")
		for _, ma := range plan.MotifAgenda {
			b.WriteString(fmt.Sprintf("  · %s：%s → %s（%s）\n", ma.Motif, ma.CurrentRole, ma.TargetRole, ma.WhyNow))
		}
	}

	if len(plan.ReaderDelta) > 0 {
		b.WriteString("- 读者新增认知：\n")
		for _, rd := range plan.ReaderDelta {
			b.WriteString(fmt.Sprintf("  · %s\n", rd))
		}
	}

	if len(plan.ForbiddenExplanations) > 0 {
		b.WriteString("- 禁止解释项：\n")
		for _, fe := range plan.ForbiddenExplanations {
			b.WriteString(fmt.Sprintf("  · %s\n", fe))
		}
	}

	if len(plan.RevisionFocus) > 0 {
		b.WriteString(fmt.Sprintf("- 修订边界：%s\n", strings.Join(plan.RevisionFocus, " / ")))
	}

	return b.String()
}
