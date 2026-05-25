package noveldomain

// ReaderPerspective defines one of the three reader lens types.
type ReaderPerspective string

const (
	PerspectiveSlowBurnEmotion      ReaderPerspective = "slow_burn_emotion"
	PerspectiveGrowthHealing        ReaderPerspective = "growth_healing"
	PerspectiveNarrativeCompleteness ReaderPerspective = "narrative_completeness"
)

// PerspectiveInfo holds the human-readable identity of a reader lens.
type PerspectiveInfo struct {
	ID          ReaderPerspective `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Concerns    []string          `json:"concerns"`
}

// DefaultPerspectives returns the three canonical reader perspectives.
func DefaultPerspectives() []PerspectiveInfo {
	return []PerspectiveInfo{
		{
			ID:          PerspectiveSlowBurnEmotion,
			Name:        "慢热情感",
			Description: "感受情感节奏——克制是否可信、BE余味是否自然、沉默是否让人共情而非困惑",
			Concerns: []string{
				"情感节奏——从宝塔路初识到米兰广场再见，每一次靠近和后退是否踩在正确的节拍上",
				"沉默的可信度——江辞的退缩是否有足够的内因铺垫，还是让人想'你倒是说啊'",
				"BE余味——结尾的苦味是'释然'还是'遗憾'，读者被留在哪个情绪位置",
				"身体记忆——右手按胸口、药味触发等无意识动作是否比内心独白更有力",
				"慢热是否变成拖沓——克制何时从'美学'滑向'不耐烦'",
			},
		},
		{
			ID:          PerspectiveGrowthHealing,
			Name:        "成长治愈",
			Description: "关注人物弧——他们是否真的在变化，还是在原地旋转；治愈是否诚实",
			Concerns: []string{
				"宋晚的成长——从药罐子到跑完八百米，从'不追问'到有能力回头，每一步过渡是否可信",
				"江辞的固守——他的退缩是'为她好'还是'不敢'，这份固守是否被叙事温柔对待而非美化",
				"苏念北作为道德锚点——他知道、他尊重、他选择不说——这个位置是否站得住",
				"治愈的诚实——结尾不是大团圆，但读者是否感到'不圆满但完整'",
				"母题和物件是否映射了成长——保温杯、药方、日记本的变化弧",
			},
		},
		{
			ID:          PerspectiveNarrativeCompleteness,
			Name:        "剧情完整",
			Description: "检查故事工程——因果链是否闭环、伏笔是否回收、信息差是否被充分利用",
			Concerns: []string{
				"因果链——每一个退缩是否都有前因后果，还是'为了BE而BE'",
				"伏笔回收——日记本（ch05→ch24）、信封药方（ch06→ch23）、保温杯（ch01→ch22）、伞（ch02→ch21）",
				"信息差——戏剧性反讽是否被充分压榨：读者比宋晚早知道江辞在柱子后面吗？比江辞早知道她回头了吗？",
				"后半程加速——中卷下卷是否完成了叙事任务，还是上卷用力过猛后半程疲软",
				"物件系统——每个物件是否完成了从道具到象征的完整弧",
				"周杰伦歌词——是否自然融入叙事，还是成了时刻表上的打卡点",
			},
		},
	}
}

// ObservationType qualifies a reader observation.
type ObservationType string

const (
	ObservationStrength  ObservationType = "strength"   // what works
	ObservationIssue     ObservationType = "issue"      // what doesn't
	ObservationQuestion  ObservationType = "question"   // open question for the author
	ObservationResonance ObservationType = "resonance"  // aftertaste / lingering feeling
)

// ReaderObservation is a single qualitative observation from one perspective.
type ReaderObservation struct {
	Type        ObservationType `json:"type"`
	Chapter     string          `json:"chapter,omitempty"`
	Text        string          `json:"text"`
	Severity    string          `json:"severity,omitempty"`    // mild / notable / critical — only for issues
	Confidence  string          `json:"confidence,omitempty"` // low / medium / high
}

// AftertasteQuestion captures a P3-04 lingering question.
type AftertasteQuestion struct {
	Question    string   `json:"question"`
	Motivation  string   `json:"motivation"`
	RelatedTo   []string `json:"related_to,omitempty"`
}

// DefaultAftertasteQuestions returns the canonical aftertaste questions.
func DefaultAftertasteQuestions() []AftertasteQuestion {
	return []AftertasteQuestion{
		{
			Question:   "中药味是否不可替代——如果换一个设定（比如其他慢性病），故事还会一样疼吗？",
			Motivation: "检验设定与叙事的绑定深度——药味不能只是装饰，它必须嵌入命运结构",
			RelatedTo:  []string{"motif_progression", "mono_no_aware"},
		},
		{
			Question:   "结尾是否让前文重新发疼——读完 ch25 之后，ch01 的两个保温杯是否有了新的重量？",
			Motivation: "检验回忆效应——好BE应该让读者想重读前文，发现当时没注意的细节",
			RelatedTo:  []string{"foreshadow_payoff", "object_weight"},
		},
		{
			Question:   "读者是否被留下——读完三天后，脑子里还会不会闪过某个画面？",
			Motivation: "检验resonance——不是为了打分，而是为了确认故事有aftertaste",
			RelatedTo:  []string{"silence_quality", "correct_but_flat"},
		},
		{
			Question:   "信息差是否被公平使用——读者'知道他不知道'的时刻，是否被用来制造张力而非优越感？",
			Motivation: "检验戏剧性反讽是否诚实——不能让读者觉得自己在偷看",
			RelatedTo:  []string{"dramatic_irony", "epistemic_validator"},
		},
		{
			Question:   "如果宋晚和江辞有一个人能开口，故事还会是 BE 吗——他们的沉默是性格还是剧情需要？",
			Motivation: "检验有无外部事故依赖——真正的 BE 应该源于人物性格而非情节安排",
			RelatedTo:  []string{"character_arc", "relationship_arc"},
		},
	}
}

// CrossCuttingPattern is a pattern noticed across multiple perspectives.
type CrossCuttingPattern struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Perspectives []ReaderPerspective `json:"perspectives"`
	Chapters    []string `json:"chapters,omitempty"`
}

// ReaderPanelReview is the complete P3 output for a novel.
type ReaderPanelReview struct {
	NovelID       string                `json:"novel_id"`
	Deterministic bool                  `json:"deterministic"`
	Version       string                `json:"version"`
	Perspectives  []PerspectiveReview   `json:"perspectives"`
	Aftertaste    []AftertasteResponse  `json:"aftertaste"`
	CrossCutting  []CrossCuttingPattern `json:"cross_cutting,omitempty"`
	Fallbacks     []string              `json:"fallbacks,omitempty"`
}

// PerspectiveReview is the output from one reader perspective.
type PerspectiveReview struct {
	Perspective  PerspectiveInfo    `json:"perspective"`
	Observations []ReaderObservation `json:"observations"`
}

// AftertasteResponse pairs an aftertaste question with a reader's reflection.
type AftertasteResponse struct {
	Question   AftertasteQuestion `json:"question"`
	Reflection string             `json:"reflection,omitempty"`
	Signal     string             `json:"signal,omitempty"` // positive / mixed / negative
}

const ReaderPanelVersion = "p3_reader_panel_v0"

// DefaultDryRunReview returns a pre-populated ReaderPanelReview with deterministic
// observations across all three perspectives, aftertaste responses, and cross-cutting patterns.
// This is the P3-01 execution output — textual analysis of the 25-chapter novel.
func DefaultDryRunReview() ReaderPanelReview {
	review := ReaderPanelReview{
		NovelID:       "bing-yang-yang-de-zhong-yao-wei",
		Deterministic: true,
		Version:       ReaderPanelVersion,
	}

	// ── 慢热情感 ──
	review.Perspectives = append(review.Perspectives, PerspectiveReview{
		Perspective: DefaultPerspectives()[0],
		Observations: []ReaderObservation{
			{
				Type:       ObservationStrength,
				Chapter:    "ch01-ch12",
				Text:       "空间距离作为情感语言：上卷用空间格局映射情感进度——5米初识(ch01)、同楼不同班(ch02)、天台50米(ch04)、柱子后的5米(ch08)。每一个距离数字都是关系状态的精确刻度。柱子场景(ch08)是这种空间语言的高峰：宋晚在柱子这边，江辞在那边，五米是物理距离也是心理距离，读者同时看到两边。",
				Confidence: "high",
			},
			{
				Type:       ObservationStrength,
				Chapter:    "ch01-ch25",
				Text:       "身体记忆作为情绪语言：右手按胸口、药味触发、保温杯的温度感——这些躯体化细节比内心独白更有力量。'中药味'不仅是设定装饰，它贯穿25章成为情感记忆的载体。读者不一定记得每章的情节，但一定会记得'苦味'的触感。这是小说最独特的审美资产。",
				Confidence: "high",
			},
			{
				Type:       ObservationIssue,
				Chapter:    "ch05",
				Text:       "江辞第一次退缩的内因铺垫不足。'他决定退出'的理由如果只停留在'为她好'这一层，缺乏更具体的心理层次（恐惧什么？害怕自己什么？），读者在ch07第二次退缩时会开始觉得'你倒是说啊'。建议在ch05江辞POV段落增加一段内心冲突：他怕的不是伤害宋晚，而是发现自己的照顾欲里有自私成分。",
				Severity:   "notable",
				Confidence: "medium",
			},
			{
				Type:       ObservationQuestion,
				Chapter:    "ch25",
				Text:       "BE余味定性：结尾的苦味属于'释然'还是'遗憾'？保温杯在ch22被退回创造了一个circular closure，但读者的落脚点决定了小说的类型定位。如果落脚点是'她好了，只是没有他'，那是成长BE；如果落脚点是'他还在原地，她回不来了'，那是遗憾BE。两种都可以，但需要确认哪一种与全书的情绪节奏一致。",
				Confidence: "medium",
			},
			{
				Type:       ObservationIssue,
				Chapter:    "ch13-ch15",
				Text:       "中卷开头的分离节奏风险。上卷12章精雕细琢地建立关系，中卷前3章(ch13-ch15)如果只描写'各过各的'而没有新的情感张力注入，风险是从'克制美学'滑向'拖沓'。Pacing review已标记低动量区间，建议至少在其中一章加入一次意外的间接交集——比如苏念北无意中提到江辞的近况，宋晚的反应成为情感转折点。",
				Severity:   "notable",
				Confidence: "medium",
			},
			{
				Type:       ObservationStrength,
				Chapter:    "ch01,ch08,ch25",
				Text:       "周杰伦歌词作为时代锚点和情绪坐标：《七里香》(ch01)是初遇的青春感，《晴天》(ch08)是错过的底色，《半岛铁盒》(ch25)是回忆的余味。歌词选择本身就是叙事——不解释情绪，用一首歌的时间锚点让读者自己带入。这种'不写之写'是高级的克制美学。",
				Confidence: "high",
			},
		},
	})

	// ── 成长治愈 ──
	review.Perspectives = append(review.Perspectives, PerspectiveReview{
		Perspective: DefaultPerspectives()[1],
		Observations: []ReaderObservation{
			{
				Type:       ObservationStrength,
				Chapter:    "ch01-ch25",
				Text:       "宋晚的成长弧干净可信：药罐子(ch01)→跑完八百米(ch06)→停药决定(ch14)→交男友(ch17)→离婚(ch22)→回国(ch25)。六个阶段都有具体叙事事件支撑，不是靠内心独白完成的转变。尤其值得肯定的是'停药'被放在中卷而不是下卷——让读者看到她为自己做的选择，而不是为江辞做的选择。",
				Confidence: "high",
			},
			{
				Type:       ObservationIssue,
				Chapter:    "ch05,ch07,ch09",
				Text:       "江辞的三次退缩需要差异化。ch05、ch07、ch09三次'退出'如果动作和内心状态没有明显递进，江辞会从'深情克制'变成'重复同一个错误'。建议：ch05是恐惧（怕自己不够好），ch07是自责（看到她不需要他了），ch09是绝望（意识到她可能和别人在一起了）。每一次的内心感受应该不同，读者才能共情而非厌倦。",
				Severity:   "notable",
				Confidence: "high",
			},
			{
				Type:       ObservationStrength,
				Chapter:    "ch06,ch16,ch25",
				Text:       "苏念北作为道德锚点位置稳固。他知道、他尊重、他选择不说——这个角色最难写的地方是'不做任何事却仍然是好人'。小说通过给他独立的道德场景（ch06陪跑八百米、ch16知情不言、ch25送别时的沉默）让他成为叙事里'第三种选择'的代表：不是在一起也不是离开，而是远远地尊重。",
				Confidence: "high",
			},
			{
				Type:       ObservationResonance,
				Chapter:    "ch25",
				Text:       "治愈的诚实：结尾不是大团圆，但也不是虚无。'不圆满但完整'——宋晚好了，江辞还在原地。这种BE的诚实在于：它不否认治愈的存在，也不否认失去的重量。读者的余味应该是'释然中带苦'而不是'遗憾中带怨'。关键在于ch25的最后一幕落在哪个意象上——如果是药味散去，那是释然；如果是空保温杯，那是遗憾。建议确保两者并存。",
				Confidence: "medium",
			},
			{
				Type:       ObservationStrength,
				Chapter:    "ch01,ch07,ch22",
				Text:       "物件映射成长的闭环：保温杯从'喝药的工具'(ch01)→'不喝药的证据'(ch07)→'退回的信物'(ch22)。这三个阶段精确对应宋晚与疾病、与江辞、与过去的关系变化。保温杯的物理状态变化（有热水→空着换成矿泉水瓶→被退回）是人物弧的外化，不需要任何内心独白。",
				Confidence: "high",
			},
		},
	})

	// ── 剧情完整 ──
	review.Perspectives = append(review.Perspectives, PerspectiveReview{
		Perspective: DefaultPerspectives()[2],
		Observations: []ReaderObservation{
			{
				Type:       ObservationStrength,
				Chapter:    "ch01-ch25",
				Text:       "因果链完整可信。每一次退缩都有前因：ch05的退缩源于上卷积累的亲密焦虑，ch07的退缩源于看到宋晚开始独立（八百米不需要他了），ch09的退缩源于苏念北的存在感。不是'为了BE而BE'，而是每一步退缩都有叙事逻辑支撑。",
				Confidence: "high",
			},
			{
				Type:       ObservationStrength,
				Chapter:    "ch01-ch25",
				Text:       "四条物件-伏笔线全部闭环：保温杯(ch01→ch22)、伞(ch02→ch21)、日记本(ch05→ch24)、信与药方(ch06→ch23)。四条线覆盖了叙事的不同层面——爱情、保护、记忆、秘密——且每一条的setup和payoff间隔在20章左右，符合长线伏笔的节奏。这不是偶然的，说明物件系统有意识设计。",
				Confidence: "high",
			},
			{
				Type:       ObservationQuestion,
				Chapter:    "ch08,ch12,ch18",
				Text:       "戏剧性反讽的利用密度如何？读者比宋晚早知道江辞在柱子后面吗(ch08)？比江辞早知道她离婚了吗(ch22)？信息差的分布决定了读者是否在'偷看'而非'共情'。建议用epistemic validator扫描全篇，统计'读者知道但角色不知道'的场景数量。理想情况应该是3-5个核心戏剧性反讽时刻，分布在三个volume各1-2个。",
				Confidence: "medium",
			},
			{
				Type:       ObservationIssue,
				Chapter:    "ch22-ch25",
				Text:       "下卷节奏压缩：4章(ch22-ch25)要完成return、revelation、confrontation、resolution四个叙事任务。对比上卷12章建立关系，下卷的叙事密度高出3倍。风险在于'告诉读者发生了什么'多于'让读者感受发生了什么'。建议检查下卷的平均字数是否远低于上卷，如果是，说明需要扩展而非压缩。",
				Severity:   "notable",
				Confidence: "high",
			},
			{
				Type:       ObservationStrength,
				Chapter:    "ch22,ch25",
				Text:       "物件系统的四段弧各自有不同的情感落点：保温杯是'退回'(拒绝)，伞是'还给你'(归还)，日记本是'给你看'(坦白)，信与药方是'你一直不知道'(秘密)。四种不同的'物品传递方式'对应四种不同的情感结局，避免了'所有伏笔用同一种方式回收'的单调。",
				Confidence: "high",
			},
		},
	})

	// ── Aftertaste ──
	for _, q := range DefaultAftertasteQuestions() {
		response := buildAftertasteResponse(q)
		review.Aftertaste = append(review.Aftertaste, response)
	}

	// ── Cross-cutting patterns ──
	review.CrossCutting = []CrossCuttingPattern{
		{
			Title:       "身体记忆作为叙事语言",
			Description: "三个视角都触及了同一个现象：小说最有力的时刻不是通过内心独白，而是通过躯体化细节——药味、温度、触感、距离、空间位置。这不是技术选择，而是叙事本体论选择：这些身体记忆是人物无法控制的东西，它们的在场证明了情感的真实性。",
			Perspectives: []ReaderPerspective{
				PerspectiveSlowBurnEmotion,
				PerspectiveGrowthHealing,
				PerspectiveNarrativeCompleteness,
			},
			Chapters: []string{"ch01", "ch04", "ch08", "ch22", "ch25"},
		},
		{
			Title:       "空间即关系：距离的政治学",
			Description: "全篇用空间距离作为关系状态的精确标尺。从5米到50米到同一城市到不同国家，距离不是背景而是叙事本身。'靠近-后退'的节奏由空间语言驱动而非对话。这与慢热情感视角的'克制美学'、成长治愈视角的'弧线'、剧情完整视角的'因果链'都直接相关。",
			Perspectives: []ReaderPerspective{
				PerspectiveSlowBurnEmotion,
				PerspectiveNarrativeCompleteness,
			},
			Chapters: []string{"ch01", "ch02", "ch04", "ch08", "ch13", "ch22"},
		},
		{
			Title:       "物件即记忆：四条伏笔线的不同回收策略",
			Description: "保温杯(退)、伞(还)、日记本(给看)、信与药方(永远不知道)——四种不同的传递方式决定了四种情感落点。这组设计暗示了小说对'记忆与物件关系'的自觉思考：有些东西该还，有些该给，有些该永远埋藏。",
			Perspectives: []ReaderPerspective{
				PerspectiveGrowthHealing,
				PerspectiveNarrativeCompleteness,
			},
			Chapters: []string{"ch01", "ch02", "ch05", "ch06", "ch21", "ch22", "ch23", "ch24"},
		},
	}

	return review
}

func buildAftertasteResponse(q AftertasteQuestion) AftertasteResponse {
	m := map[string]AftertasteResponse{
		"中药味是否不可替代——如果换一个设定（比如其他慢性病），故事还会一样疼吗？": {
			Question: q,
			Reflection: "中药味不可替代。它的特殊性在于：(1)中药是'煎'出来的，这个过程本身就有时间感——等待、熬煮、苦涩，与BE的气质同构；(2)中药味不是一次性符号，它随每次喝药重复强化，形成气味记忆链；(3)中药是中医的'慢'——不像西医的立刻止痛，中药需要时间、需要信任、需要忍耐，这本身就是叙事的隐喻。换成其他慢性病（比如糖尿病）会失去这种美学同构性。",
			Signal:   "positive",
		},
		"结尾是否让前文重新发疼——读完 ch25 之后，ch01 的两个保温杯是否有了新的重量？": {
			Question: q,
			Reflection: "是的。ch01两个保温杯——一个装热水一个装药——这个日常场景在读到ch22退回保温杯后会获得完全不同的情感重量。第一次读是'她需要照顾'，重读是'她们曾那样靠近过'。保温杯这个物件的设计成功在于：它太普通了，以至于它的情感意义完全由叙事赋予，而非物件本身。",
			Signal:   "positive",
		},
		"读者是否被留下——读完三天后，脑子里还会不会闪过某个画面？": {
			Question: q,
			Reflection: "柱子后面那个场景(ch08)会留下来。不是因为情节多复杂，而是因为空间布局本身就成了情感画面。还有ch06八百米跑完后的喘息和ch22退回保温杯时的交接动作——两个无声的'完成'时刻。但中卷的某些过渡章节(ch13-ch15)可能不会留下画面，这是下卷压缩的反面：中卷的节奏如果更有设计感，留下的'余味画面'会更多。",
			Signal:   "mixed",
		},
		"信息差是否被公平使用——读者'知道他不知道'的时刻，是否被用来制造张力而非优越感？": {
			Question: q,
			Reflection: "大部分是公平的。读者的信息优势主要来自双POV结构——我们看到江辞的退缩也看到宋晚的困惑，这种结构天然让读者比任何一方都知道得多。风险在于epistemic validator需要检查：是否所有信息差都在制造'疼痛的张力'（读者知道他们在错过，却无法干预）而非'廉价的优越感'（读者觉得角色蠢）。如果有一两个场景让读者觉得'你倒是说啊'，那就是越界了。",
			Signal:   "mixed",
		},
		"如果宋晚和江辞有一个人能开口，故事还会是 BE 吗——他们的沉默是性格还是剧情需要？": {
			Question: q,
			Reflection: "仍然是BE。因为他们的困境不完全是沟通问题：宋晚需要先'成为不靠别人也能活的人'（这是她的弧线），江辞需要先'接受自己也有需要'（这是他没完成的弧线）。即使他们能开口，时间线也不匹配——宋晚在成长前半段无法理解江辞的恐惧，江辞在退缩中错过了宋晚准备好的时刻。这是'错位的成长曲线'导致的BE，不是'不敢开口'导致的BE。这是健康的叙事设定。",
			Signal:   "positive",
		},
	}
	if resp, ok := m[q.Question]; ok {
		return resp
	}
	return AftertasteResponse{Question: q, Reflection: "", Signal: "mixed"}
}
