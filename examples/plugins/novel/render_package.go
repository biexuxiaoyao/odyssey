package novel

import (
	"context"
	"fmt"
	"strings"
)

const zhongyaoweiWorldID = "zhongyaowei_world"

// StoryContract is the executable story boundary for one chapter.
// It is derived from existing chapter, seeder, and world-engine fixtures rather
// than maintained as a fourth source of truth.
type StoryContract struct {
	WorldID          string
	Title            string
	Mainline         string
	VolumeGoal       string
	ChapterGoal      string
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
	ForbiddenFacts       []ForbiddenFact
	RecentUnderwater     []string
	CharacterStates      []Character
	OpenPlotThreads      []PlotThread
	RelevantObjects      []Object
	OpenConsequences     []string
	EventLogTail         []string
	WorldInitialized     bool
	InitializationIssues []string
}

// ChapterRenderPackage is the only object the renderer should need in order
// to turn a world slice into chapter prose.
type ChapterRenderPackage struct {
	Chapter         ChapterDef
	Contract        StoryContract
	Snapshot        WorldStateSnapshot
	PreviousSummary string
	PreviousText    string
}

func BuildStoryContract(ch ChapterDef) StoryContract {
	contract := StoryContract{
		WorldID:        zhongyaoweiWorldID,
		Title:          "病怏怏的中药味",
		Mainline:       "药味联结 -> 退缩 -> 错过 -> 回响 -> 闭合",
		ChapterGoal:    ch.EmotionalTarget,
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
		weSnap.CharacterStates = charactersForChapter(chapterNum)
		weSnap.OpenPlotThreads = openPlotThreadsForChapter(chapterNum)
		weSnap.RelevantObjects = objectsForChapter(chapterNum)
		return *weSnap
	}

	// Fallback: seeder-derived logic when World Engine is unavailable.
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          chapterNum,
		POVCharacterIDs:  p.povForChapter(chapterNum),
		RecentUnderwater: append([]string(nil), p.underwaterEventDescs...),
	}

	snapshot.CharacterStates = charactersForChapter(chapterNum)
	snapshot.OpenPlotThreads = openPlotThreadsForChapter(chapterNum)
	snapshot.RelevantObjects = objectsForChapter(chapterNum)
	snapshot.OpenConsequences = openConsequencesForChapter(chapterNum)

	for _, cid := range snapshot.POVCharacterIDs {
		for _, fact := range knownFactsForCharacterID(cid) {
			if !containsString(snapshot.KnownFacts, fact) {
				snapshot.KnownFacts = append(snapshot.KnownFacts, fact)
			}
		}
	}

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
			WordTarget: p.wordsPerBatch,
			KeyDetails: []string{fmt.Sprintf("写出第%d章正文", n)},
		}
	}

	return ChapterRenderPackage{
		Chapter:         ch,
		Contract:        BuildStoryContract(ch),
		Snapshot:        p.buildWorldStateSnapshot(n),
		PreviousSummary: summaries,
		PreviousText:    p.previousChapterContextText(n),
	}
}

func (pkg ChapterRenderPackage) Prompt() string {
	var b strings.Builder
	b.WriteString(BuildChapterPrompt(pkg.Chapter))

	if pkg.PreviousSummary != "" {
		b.WriteString("\n=== 前文提要 ===\n")
		b.WriteString(pkg.PreviousSummary)
		b.WriteString("\n")
	}
	if pkg.PreviousText != "" {
		b.WriteString(pkg.PreviousText)
	}

	b.WriteString("\n=== StoryContract：主线与世界规则 ===\n")
	b.WriteString(fmt.Sprintf("- 世界：%s\n", pkg.Contract.Title))
	b.WriteString(fmt.Sprintf("- 主线：%s\n", pkg.Contract.Mainline))
	if pkg.Contract.VolumeGoal != "" {
		b.WriteString(fmt.Sprintf("- 卷目标：%s\n", pkg.Contract.VolumeGoal))
	}
	if pkg.Contract.ChapterGoal != "" {
		b.WriteString(fmt.Sprintf("- 本章目标：%s\n", pkg.Contract.ChapterGoal))
	}
	writeBulletSection(&b, "世界规则", pkg.Contract.WorldRules)
	writeBulletSection(&b, "永不揭示", pkg.Contract.NeverRevealFacts)

	if len(pkg.Contract.ActiveThreads) > 0 {
		b.WriteString("\n当前情节线状态：\n")
		for _, thread := range pkg.Contract.ActiveThreads {
			b.WriteString(fmt.Sprintf("- %s：%s。%s\n", thread.Title, statusLabel(thread.Status), thread.Description))
		}
	}
	if len(pkg.Contract.RelevantGoals) > 0 {
		b.WriteString("\n相关叙事目标：\n")
		for _, goal := range pkg.Contract.RelevantGoals {
			b.WriteString(fmt.Sprintf("- %s：%s\n", goal.Title, goal.Description))
		}
	}
	if len(pkg.Contract.RelevantObjects) > 0 {
		b.WriteString("\n相关物件轨迹：\n")
		for _, obj := range pkg.Contract.RelevantObjects {
			b.WriteString(fmt.Sprintf("- %s：%s；状态=%s；意义=%s\n", obj.Name, obj.Description, obj.Status, obj.Significance))
		}
	}

	b.WriteString("\n=== WorldStateSnapshot：本章世界快照 ===\n")
	if len(pkg.Snapshot.InitializationIssues) > 0 {
		b.WriteString("初始化告警：\n")
		for _, issue := range pkg.Snapshot.InitializationIssues {
			b.WriteString(fmt.Sprintf("- %s\n", issue))
		}
	}
	if len(pkg.Snapshot.CharacterStates) > 0 {
		b.WriteString("角色当前状态：\n")
		for _, ch := range pkg.Snapshot.CharacterStates {
			b.WriteString(fmt.Sprintf("- %s：mood=%s；beliefs=%s；goals=%s\n",
				ch.Name, ch.Mood, compactBeliefs(ch.Beliefs), strings.Join(ch.Goals, " / ")))
		}
	}
	writeBulletSection(&b, "POV 已知事实", pkg.Snapshot.KnownFacts)
	if len(pkg.Snapshot.ForbiddenFacts) > 0 {
		b.WriteString("\nPOV 禁止知道/禁止直写事实：\n")
		for _, fact := range pkg.Snapshot.ForbiddenFacts {
			b.WriteString(fmt.Sprintf("- [%s] %s\n", fact.Sensitivity, fact.Statement))
		}
	}
	writeBulletSection(&b, "水下世界事件（正文不直接解释，但要塑造水面表现）", pkg.Snapshot.RecentUnderwater)
	writeBulletSection(&b, "未闭合后果", pkg.Snapshot.OpenConsequences)

	b.WriteString("\n=== 渲染指令 ===\n")
	b.WriteString("- 只写读者能看到的水面内容；水下动机通过动作、距离、沉默、物件和气味留下痕迹。\n")
	b.WriteString("- 不要把水下摘要改写成解释性旁白，不要替非 POV 角色直接剖白。\n")
	b.WriteString("- 若正文需要显著行为，必须能在 StoryContract 或 WorldStateSnapshot 中找到根因。\n")

	// ── 1. NPC 时间线：非POV角色在本章窗口内的经历 ──
	npcTimeline := buildNPCTimelineSection(pkg)
	if npcTimeline != "" {
		b.WriteString(npcTimeline)
	}

	// ── 2. 因果上下文：本章活跃的因果链 ──
	causalSection := buildCausalContextSection(pkg)
	if causalSection != "" {
		b.WriteString(causalSection)
	}

	// ── 3. 世界规则提醒：标注本章关键度 ──
	rulesSection := buildWorldRulesSection(pkg)
	if rulesSection != "" {
		b.WriteString(rulesSection)
	}

	return b.String()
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
