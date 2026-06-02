package noveldomain

import (
	"context"
	"fmt"

	"github.com/odyssey-ai/odyssey/internal/knowledge"
)

// SeedNovelKnowledge populates the knowledge manager with all initial entities
// from 病怏怏的中药味 — characters, plot threads, objects, foreshadowing,
// narrative goals, and world facts. Call once before chapter execution.
//
// When seedData is non-nil (loaded from character_seed.json), it replaces the
// hardcoded seeder functions entirely. Pass nil to use hardcoded defaults.
func SeedNovelKnowledge(ctx context.Context, mgr *knowledge.Manager, taskID string, seedData *NovelSeedData) (*knowledge.Version, error) {
	var writes []knowledge.Write

	if seedData != nil {
		// Use loaded JSON data — replaces all 7 hardcoded seeder.go functions
		writes = append(writes, SeedCharactersFromData(seedData)...)
		writes = append(writes, SeedPlotThreadsFromData(seedData)...)
		writes = append(writes, SeedObjectsFromData(seedData)...)
		writes = append(writes, SeedForeshadowingFromData(seedData)...)
		writes = append(writes, SeedNarrativeGoalsFromData(seedData)...)
		writes = append(writes, SeedMetaBeliefsFromData(seedData)...)
		writes = append(writes, SeedWorldFactsFromData(seedData)...)
	} else {
		// Hardcoded defaults (backward compatibility for when novelDataDir is not set)
		writes = append(writes, seedCharacters()...)
		writes = append(writes, seedPlotThreads()...)
		writes = append(writes, seedObjects()...)
		writes = append(writes, seedForeshadowing()...)
		writes = append(writes, seedNarrativeGoals()...)
		writes = append(writes, seedMetaBeliefs()...)
		writes = append(writes, seedWorldFacts()...)
	}

	req := knowledge.WriteRequest{
		TaskID:         taskID,
		PluginID:       PluginID,
		CurrentVersion: "", // initial seed
		Writes:         writes,
	}

	return mgr.CreateSnapshot(ctx, req, NovelSchema())
}

func seedCharacters() []knowledge.Write {
	chars := []Character{
		{
			Name: "宋晚",
			Role: "女主角",
			Beliefs: []Belief{
				{Statement: "人走了就不要追", Strength: 0.9},
				{Statement: "我不需要别人", Strength: 0.7},
			},
			Goals:             []string{"过正常的生活", "不再被当作病人"},
			LastActiveChapter: 0,
			KnownFacts: []string{
				"小学三年级心脏手术，住院两个月",
				"最好的朋友来一次就不再来了",
				"母亲从来不问父亲什么时候回家",
				"江辞在宝塔路上绕路等她",
				"初中毕业收到一封信，以为是别人的",
			},
			Secrets: []string{
				"她在车站回头是在等他",
				"她闻到药味时右手会按左胸口",
				"那盒没署名的药是她送的",
			},
		},
		{
			Name: "江辞",
			Role: "男主角",
			Beliefs: []Belief{
				{Statement: "我会拖慢她", Strength: 0.95},
				{Statement: "她好了就不需要我了", Strength: 0.9},
				{Statement: "我是一个病人，不配拥有", Strength: 0.85},
			},
			Goals:             []string{"不拖慢宋晚", "让她过没有药味的生活"},
			LastActiveChapter: 0,
			KnownFacts: []string{
				"小学被孤立——'他有怪味'",
				"初中被叫'药罐子'但宋晚不嫌弃",
				"宋晚的药味在变淡",
				"她跑完了八百米",
				"她结婚了",
			},
			Secrets: []string{
				"信是写给她的",
				"药方是为她调的",
				"去了车站但没走过去",
				"去了婚礼但在街对面淋雨",
				"烧了一个铁盒子（内容永不揭示）",
				"日记第5章划掉的那行字（永不揭示）",
			},
		},
		{
			Name: "苏念北",
			Role: "江辞发小，真相传递者",
			Beliefs: []Belief{
				{Statement: "江辞的决定是错的但我尊重他", Strength: 0.8},
				{Statement: "如果有一天需要，替他说", Strength: 0.9},
			},
			Goals:             []string{"守着江辞的秘密直到必须说"},
			LastActiveChapter: 0,
			KnownFacts: []string{
				"看过江辞半夜哮喘发作",
				"江辞在躲宋晚",
				"江辞存着宋晚的照片",
				"婚礼红包是江辞给的",
				"江辞烧了一些东西但不知道是什么",
			},
			Secrets: []string{
				"决定'以后替他说'——等了十四年",
			},
		},
		{
			Name: "江辞母亲",
			Role: "江辞的母亲，沉默的照料者",
			Beliefs: []Belief{
				{Statement: "煎药是我唯一能做的事", Strength: 0.9},
			},
			Goals:             []string{"让儿子少受一点苦"},
			LastActiveChapter: 0,
			KnownFacts: []string{
				"手上常年煎药有烫伤旧疤",
				"砂锅盖子有一个缺口",
				"儿子走了以后还继续煎药",
			},
			Secrets: []string{},
		},
		{
			Name: "李素云",
			Role: "宋晚母亲",
			Beliefs: []Belief{
				{Statement: "人走了就不要追", Strength: 0.95},
			},
			Goals:             []string{"让女儿的心脏好起来"},
			LastActiveChapter: 0,
			KnownFacts:        []string{"从来不问丈夫什么时候回家"},
			Secrets:           []string{},
		},
		{
			Name: "宋远志",
			Role: "宋晚父亲，中药医师",
			Beliefs: []Belief{
				{Statement: "用最好的方子调好女儿的身体", Strength: 0.9},
			},
			Goals:             []string{"调好女儿的心脏"},
			LastActiveChapter: 0,
			KnownFacts: []string{
				"为女儿调配药方",
				"药方加减调整——少一味苦药",
			},
			Secrets: []string{},
		},
		{
			Name: "陈凛",
			Role: "宋晚大学男友，篮球队",
			Beliefs: []Belief{
				{Statement: "她说没说过'我爱你'意味着不爱我", Strength: 0.7},
			},
			Goals:             []string{"和宋晚在一起"},
			LastActiveChapter: 0,
			KnownFacts:        []string{"嘴里有薄荷糖味道", "健康、运动型"},
			Secrets:           []string{},
		},
		{
			Name: "周昀",
			Role: "宋晚前夫，条件合适的人",
			Beliefs: []Belief{
				{Statement: "婚姻是条件的匹配", Strength: 0.6},
			},
			Goals:             []string{"维持体面的婚姻"},
			LastActiveChapter: 0,
			KnownFacts:        []string{"出轨导致离婚", "没有孩子"},
			Secrets:           []string{},
		},
		{
			Name:    "王海",
			Role:    "江辞大学室友",
			Beliefs: []Belief{},
			Goals:   []string{},
			KnownFacts: []string{
				"习惯了半夜被江辞的喘息声吵醒",
				"在江辞床头备一瓶水",
			},
			Secrets: []string{},
		},
		{
			Name:    "林晓",
			Role:    "急诊室护士，江辞初中同学",
			Beliefs: []Belief{},
			Goals:   []string{},
			KnownFacts: []string{
				"急诊室的钟永远停在凌晨三点",
				"认识江辞——不需要登记",
			},
			Secrets: []string{
				"不知道江辞认识宋晚",
			},
		},
	}

	var writes []knowledge.Write
	for _, c := range chars {
		writes = append(writes, NewCharacter(c))
	}
	return writes
}

func seedPlotThreads() []knowledge.Write {
	threads := []PlotThread{
		{
			Title:       "药味联结",
			Description: "中药味是两个人之间距离的物理量度。从初二保温杯碰在一起，到药味变淡，到遗忘，到米兰触发——药味浓度=亲密度的代理变量。",
			Status:      "active", IntroducedChapter: 1, ResolvedChapter: 22,
		},
		{
			Title:       "江辞的退缩",
			Description: "江辞因为'我会拖慢她'的信念，在高中时期完成三次退缩：不挽留、关窗、主动拒绝。第9章正式承认退出。是所有错过的因果源头。",
			Status:      "active", IntroducedChapter: 3, ResolvedChapter: 9,
		},
		{
			Title:       "宋晚的不追问",
			Description: "宋晚从母亲那里学会'人走了就不要追'。江辞后退时她不追问——不是冷漠，是性格使然。这个不追问导致了遗忘。在第20章因身体记忆被打破。",
			Status:      "active", IntroducedChapter: 1, ResolvedChapter: 20,
		},
		{
			Title:       "苏念北的契约",
			Description: "苏念北是唯一知道江辞真实想法的人。他在第10章确认江辞不会主动，在第15章决定'以后替他说'。这个契约等了14年，在第24章完成。",
			Status:      "active", IntroducedChapter: 10, ResolvedChapter: 24,
		},
		{
			Title:       "车站错过",
			Description: "第12章宋晚去南京上学，在车站回头看了一眼——是在等他。江辞穿着黑色外套站在柱子后面——没走过去。两个人都以为对方没来。",
			Status:      "active", IntroducedChapter: 12, ResolvedChapter: 24,
		},
		{
			Title:       "婚礼的雨",
			Description: "第18章宋晚结婚。江辞站在酒店对面街上淋雨——四十米外。说'我没带伞'——和初二那年一样但没人递伞。红包塞了一个月工资。",
			Status:      "active", IntroducedChapter: 18, ResolvedChapter: 24,
		},
		{
			Title:       "药盒误信",
			Description: "第19章宋晚听说江辞身体差，托人带进口药没有署名。他放在床头六年没拆——以为是苏念北送的。第24章她发现那盒没拆的药——六年，没拆本身就是回执。",
			Status:      "active", IntroducedChapter: 19, ResolvedChapter: 24,
		},
		{
			Title:       "米兰味道",
			Description: "第22章宋晚在米兰大教堂广场闻到中药味——路人拧开深蓝色保温杯。她在广场转三圈喊'江辞'。全书情绪峰值。药味从两个人的信物变成陌生人的随机物品。",
			Status:      "active", IntroducedChapter: 22, ResolvedChapter: 22,
		},
	}

	var writes []knowledge.Write
	for _, t := range threads {
		writes = append(writes, NewPlotThread(t))
	}
	return writes
}

func seedObjects() []knowledge.Write {
	objs := []Object{
		{
			Name: "保温杯", Description: "旋盖，超市最便宜的那种。两人各有一个。",
			TrajectoryType: "镜像回收", CurrentHolder: "路人（米兰）",
			FirstAppearedChapter: 1, LastSeenChapter: 22,
			Status:       "lost",
			Significance: "从两个人的信物变成陌生人的随机物品——'他们的保温杯'最后只是'一个保温杯'",
		},
		{
			Name: "黑色歪骨伞", Description: "一把旧伞，一根伞骨是歪的，从来没有人修过它。",
			TrajectoryType: "伏笔回收", CurrentHolder: "江辞（墙角）",
			FirstAppearedChapter: 2, LastSeenChapter: 21,
			Status:       "resolved",
			Significance: "从'他给她的伞'变成'没有人给他的伞'——第2章和第18章镜面对称",
		},
		{
			Name: "砂锅", Description: "黑褐色陶罐，盖子有一个缺口。江辞家和宋晚家各有一个。",
			TrajectoryType: "贯穿", CurrentHolder: "江辞母亲",
			FirstAppearedChapter: 3, LastSeenChapter: 23,
			Status:       "cold",
			Significance: "砂锅是母亲的台词——从'煎着'到'凉了'——母亲停止煎药的时刻",
		},
		{
			Name: "信与药方", Description: "白信封折得很整齐，正面一句话'等我病好了，我跟你去意大利'，背面是手写药方。",
			TrajectoryType: "伏笔回收", CurrentHolder: "宋晚",
			FirstAppearedChapter: 6, LastSeenChapter: 23,
			Status:       "resolved",
			Significance: "全书最重要伏笔回收——认知鸿沟从第6章建立到第23章闭合",
		},
		{
			Name: "日记本", Description: "江辞的日记。第5章划掉一行字（纸都破了），第9章写三行字（含《安静》歌词）。",
			TrajectoryType: "贯穿", CurrentHolder: "宋晚",
			FirstAppearedChapter: 5, LastSeenChapter: 24,
			Status:       "transferred",
			Significance: "两处墨迹——一处她认出了（歌词），一处她永远不知道（第5章划掉的字）",
		},
		{
			Name: "药盒", Description: "进口药，没有署名。",
			TrajectoryType: "伏笔回收", CurrentHolder: "宋晚（回收后）",
			FirstAppearedChapter: 19, LastSeenChapter: 24,
			Status:       "resolved",
			Significance: "全书最安静的认知鸿沟闭合——六年，没拆，一句话都不用说",
		},
		{
			Name: "照片（走廊背影）", Description: "宋晚在高中走廊上的背影——高三毕业那天远远用手机拍的，像素很差。",
			TrajectoryType: "暗线", CurrentHolder: "未知（可能已烧毁）",
			FirstAppearedChapter: 10, LastSeenChapter: 15,
			Status:       "unknown",
			Significance: "他保存她的方式——不是正面，是背影。不是近的，是远的。不是合照，是她不知道被拍的时候",
		},
		{
			Name: "盗版磁带", Description: "《十一月的萧邦》盗版磁带，音质很差。",
			TrajectoryType: "回收", CurrentHolder: "江辞（已故）",
			FirstAppearedChapter: 3, LastSeenChapter: 21,
			Status:       "destroyed",
			Significance: "绕磁带的手很稳——和初中帮她整理卷子时一样稳。不是说什么，是动作。",
		},
		{
			Name: "铁盒子", Description: "金属盒子。里面装了什么——永不揭示。被烧掉了。",
			TrajectoryType: "永不揭示", CurrentHolder: "无（已烧毁）",
			FirstAppearedChapter: 21, LastSeenChapter: 21,
			Status:       "destroyed",
			Significance: "不可追溯的随机种子——不是所有因果都能被解释。空洞本身就是世界的真实感。",
		},
	}

	var writes []knowledge.Write
	for _, o := range objs {
		writes = append(writes, NewObject(o))
	}
	return writes
}

func seedForeshadowing() []knowledge.Write {
	items := []Foreshadowing{
		{
			Description:    "深蓝色保温杯在第22章米兰广场作为路人随机物品重现——风把味道吹了二十米",
			PlantedChapter: 1, PayoffChapter: 22, Status: "planted",
		},
		{
			Description:    "黑色歪骨伞在第2章递给她，第21章他撑开又合上——放在墙角一个她以后也不会看见的地方",
			PlantedChapter: 2, PayoffChapter: 21, Status: "planted",
		},
		{
			Description:    "信与药方在第6章被以为是别人的，第23章她终于看清背面是他为她调的方子",
			PlantedChapter: 6, PayoffChapter: 23, Status: "planted",
		},
		{
			Description:    "日记本第5章划掉一行字（纸都破了），第24章她摸到纸痕但永远不会知道写的是什么",
			PlantedChapter: 5, PayoffChapter: 24, Status: "planted",
		},
		{
			Description:    "身体记忆——右手按左胸口——第20章触发，第25章做最后一次（已经不疼了）",
			PlantedChapter: 20, PayoffChapter: 25, Status: "planted",
		},
	}

	var writes []knowledge.Write
	for _, f := range items {
		writes = append(writes, NewForeshadowing(f))
	}
	return writes
}

// NarrativeGoals returns the raw narrative goal definitions for the novel.
func NarrativeGoals() []NarrativeGoal {
	return []NarrativeGoal{
		{
			Title: "上卷·苦香", Description: "让读者以为这是温暖的故事，然后把联结切断。读者在第12章合上书时感到不安但说不清为什么。",
			TargetWindowStart: 1, TargetWindowEnd: 12,
			DriftStatus: "on_track",
			DriftDetail: "",
		},
		{
			Title: "中卷·散了", Description: "让读者窒息——两个人在各自世界里向前走，但读者知道他们在错过。读者在第16章成为唯一记得的人。",
			TargetWindowStart: 13, TargetWindowEnd: 21,
			DriftStatus: "on_track",
			DriftDetail: "",
		},
		{
			Title: "下卷·回响", Description: "引爆所有因果链，一击毙命。然后归于寂静。读者在第22章屏住呼吸，在第24章为第3章的砂锅哭，在第25章呼出来。",
			TargetWindowStart: 22, TargetWindowEnd: 25,
			DriftStatus: "on_track",
			DriftDetail: "",
		},
		{
			Title: "全局·药味曲线", Description: "气味浓度从1.0→断裂→0→残留触发→1.0峰值→归零。药味每淡一分，江辞就远一寸。",
			TargetWindowStart: 1, TargetWindowEnd: 25,
			DriftStatus: "on_track",
			DriftDetail: "",
		},
		{
			Title: "全局·认知鸿沟闭合", Description: "所有认知鸿沟必须在第23-24章填平。永不闭合三项：铁盒子内容、日记第5章划掉的字、米兰保温杯的主人。",
			TargetWindowStart: 23, TargetWindowEnd: 24,
			DriftStatus: "on_track",
			DriftDetail: "",
		},
	}
}

func seedNarrativeGoals() []knowledge.Write {
	var writes []knowledge.Write
	for _, g := range NarrativeGoals() {
		writes = append(writes, NewNarrativeGoal(g))
	}
	return writes
}

func seedMetaBeliefs() []knowledge.Write {
	pairs := DefaultCharacterPairs()
	var writes []knowledge.Write
	for _, pair := range pairs {
		writes = append(writes, NewCharacterPair(pair))
	}
	return writes
}

func seedWorldFacts() []knowledge.Write {
	// Collect chapter-referenced locations and objects from AllChapters
	factSet := map[string]WorldFact{
		"宝塔路": {
			Statement: "宝塔路两旁全是梧桐树，秋天叶子落一地。路不宽。两侧是老旧小区。",
			Category:  "地点", KnownBy: []string{"宋晚", "江辞", "苏念北"}, RevealedChapter: 1,
		},
		"化肥厂烟囱": {
			Statement: "化肥厂在宝塔路附近，白色的烟，味道刺鼻。第1章出现，第25章拆了。",
			Category:  "地点", KnownBy: []string{"宋晚", "江辞"}, RevealedChapter: 1,
		},
		"江辞家": {
			Statement: "老小区四楼，没有电梯。楼梯间有中药味。砂锅在煤气灶上。",
			Category:  "地点", KnownBy: []string{"宋晚", "江辞", "江辞母亲", "苏念北"}, RevealedChapter: 3,
		},
		"市重点高中": {
			Statement: "城东。三班和七班不在同一层。课间操广播站放歌。",
			Category:  "地点", KnownBy: []string{"宋晚", "江辞", "苏念北"}, RevealedChapter: 7,
		},
		"徐州客运站": {
			Statement: "第12章车站送别。候车室有柱子。便利店放音乐。",
			Category:  "地点", KnownBy: []string{"宋晚", "江辞"}, RevealedChapter: 12,
		},
		"南京大学": {
			Statement: "宋晚就读。有操场看台（第13章初吻）、食堂、宿舍。",
			Category:  "地点", KnownBy: []string{"宋晚", "陈凛"}, RevealedChapter: 13,
		},
		"县中学": {
			Statement: "江辞工作的地方。带初二物理。",
			Category:  "地点", KnownBy: []string{"江辞"}, RevealedChapter: 17,
		},
		"新街口中药房": {
			Statement: "南京新街口小巷子里。隔壁是奶茶店。第16章宋晚路过但没想起来。",
			Category:  "地点", KnownBy: []string{"宋晚"}, RevealedChapter: 16,
		},
		"米兰大教堂广场": {
			Statement: "鸽子。石柱。钟声。游客。附近有一个中药铺但第22章不出现。",
			Category:  "地点", KnownBy: []string{"宋晚"}, RevealedChapter: 22,
		},
		"中药味": {
			Statement: "中药味是core sensory system。药味浓度=两个人之间距离的物理量度。苦香苦香的，像煮了一下午的砂锅。",
			Category:  "感官系统", KnownBy: []string{"宋晚", "江辞", "江辞母亲"}, RevealedChapter: 1,
		},
		"周杰伦": {
			Statement: "仅5个锚点：第3章盗版磁带、第8章广播站《晴天》、第9章日记歌词、第23章歌名、第25章挂件。不是歌单，是一个人的半生。",
			Category:  "文化标记", KnownBy: []string{"宋晚", "江辞"}, RevealedChapter: 3,
		},
		"非典": {
			Statement: "2003年3月。校门口量体温。江辞被拦住——激素药让他体温偏高。",
			Category:  "历史事件", KnownBy: []string{"江辞"}, RevealedChapter: 10,
		},
		"汶川地震": {
			Statement: "2008年5月。大学里组织捐款。宋晚捐了。江辞从伙食费里扣的——没告诉任何人。",
			Category:  "历史事件", KnownBy: []string{"宋晚", "江辞"}, RevealedChapter: 17,
		},
	}

	var writes []knowledge.Write
	for _, f := range factSet {
		writes = append(writes, NewWorldFact(f))
	}
	return writes
}

// UpdateKnowledgeFromChapter returns knowledge writes that update entity state
// after a chapter completes. Called by exit hooks.
func UpdateKnowledgeFromChapter(ch ChapterDef) []knowledge.Write {
	var writes []knowledge.Write

	// Update character last_active_chapter for all characters in this chapter
	for _, cc := range ch.Characters {
		writes = append(writes, knowledge.Write{
			EntityType: EntityCharacter,
			EntityID:   cc.Name,
			Payload:    []byte(fmt.Sprintf(`{"last_active_chapter":%d,"mood":"%s"}`, ch.Number, cc.State)),
		})
	}

	// Update plot thread statuses
	for _, pt := range ch.PlotThreads {
		writes = append(writes, knowledge.Write{
			EntityType: EntityPlotThread,
			EntityID:   pt.Title,
			Payload:    []byte(fmt.Sprintf(`{"status":"%s"}`, pt.Status)),
		})
	}

	// Update object last_seen and current_holder
	for _, obj := range ch.Objects {
		updates := fmt.Sprintf(`{"last_seen_chapter":%d`, ch.Number)
		if obj.LastApp {
			updates += `,"status":"resolved"`
		}
		updates += "}"
		writes = append(writes, knowledge.Write{
			EntityType: EntityObject,
			EntityID:   obj.Name,
			Payload:    []byte(updates),
		})
	}

	// Update foreshadowing status
	for _, fs := range ch.Foreshadowing {
		writes = append(writes, knowledge.Write{
			EntityType: EntityForeshadowing,
			EntityID:   fs.Description,
			Payload:    []byte(fmt.Sprintf(`{"status":"%s"}`, fs.Status)),
		})
	}

	return writes
}
