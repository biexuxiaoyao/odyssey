package noveldomain

// ChapterDef defines the metadata and knowledge context for a single chapter.
type ChapterDef struct {
	Number     int
	Title      string
	Volume     string  // "上卷·苦香", "中卷·散了", "下卷·回响"
	VolumeNum  int     // 1, 2, 3
	TimeLabel  string  // e.g. "1999年秋，初二重新分班"
	POV        string  // "宋晚", "江辞", "苏念北", "宋晚+江辞"
	ScentLevel float64 // 0.0 (none) to 1.0 (strong)
	WordTarget int     // ~6000

	// Writing guidance
	EmotionalTarget string
	KeyDetails      []string // bullet points from outline
	Constraints     []string // forbidden sentences / traps
	JayChouSong     string   // song name, empty if none
	JayChouUsage    string   // how the song appears
	BeatType        string   `json:"beat_type,omitempty"`     // 情感节拍类型
	MonoNoAware     string   `json:"mono_no_aware,omitempty"` // 物哀瞬间描述

	// Knowledge entities present in this chapter
	Characters    []ChapterChar
	Objects       []ChapterObj
	PlotThreads   []ChapterThread
	Foreshadowing []ChapterShadow
}

type ChapterChar struct {
	Name  string
	State string // what they're like / doing in this chapter
	POV   bool   // is this chapter from their POV?
}

type ChapterObj struct {
	Name     string
	FirstApp bool // first appearance in the novel
	LastApp  bool // last appearance
	Note     string
}

type ChapterThread struct {
	Title  string
	Status string // "introduced", "active", "progressed", "resolved"
}

type ChapterShadow struct {
	Description    string
	PlantedChapter int
	PayoffChapter  int
	Status         string // "planted", "reinforced"
}

// ── Intentional residual markers ────────────────────────────────
//
// These maps mark plot threads / objects that are intentionally left
// open by design (e.g. ambient mood threads, deliberate ambiguity).
// Items listed here become `intentional_choice` residuals in the
// final audit — surfaced for visibility but NOT counted as failures.
//
// DO NOT add real unresolved bugs here (e.g. 米兰味道, 黑色歪骨伞,
// meta belief drift). Those must remain `prose_unresolved` until
// fixed in prose. Seed only items confirmed open-by-design in
// plot_threads.yaml or chapter notes.
//
// Each entry's value is a short reason string for documentation /
// report use.
//
// intentionalPlotThreads is empty by design: all 8 current plot
// threads (药味联结, 江辞的退缩, 宋晚的不追问, 苏念北的契约, 车站错过,
// 婚礼的雨, 药盒误信, 米兰味道) are genuinely resolved in the narrative
// arc. If a future thread is intentionally left unresolved (e.g. an
// ambient mood thread that never "closes"), add it here.
var intentionalPlotThreads = map[string]string{}

var intentionalObjects = map[string]string{
	// 铁盒子 — trajectory "永不揭示", contents deliberately never
	// revealed and burned. Essential narrative negative space: the
	// reader is meant to wonder, not to know.
	"铁盒子": "contents deliberately never revealed — essential narrative negative space",

	// 照片（走廊背影） — trajectory "暗线", fate deliberately ambiguous
	// (possibly burned). Serves as emotional anchor for the unspoken
	// relationship; resolution would diminish its weight.
	"照片（走廊背影）": "fate deliberately ambiguous — emotional anchor without definitive closure",
}

// IsIntentionalPlotThread reports whether a plot thread title is marked
// as intentionally open-by-design. Returns the reason if true.
func IsIntentionalPlotThread(title string) (string, bool) {
	r, ok := intentionalPlotThreads[title]
	return r, ok
}

// IsIntentionalObject reports whether an object name is marked as
// intentionally open-by-design. Returns the reason if true.
func IsIntentionalObject(name string) (string, bool) {
	r, ok := intentionalObjects[name]
	return r, ok
}

// AllChapters contains all 25 chapters of 病怏怏的中药味.
var AllChapters = []ChapterDef{
	// ═══════════════════════════════════════════════════════
	// 上卷 · 苦香（12章）
	// ═══════════════════════════════════════════════════════

	{
		Number: 1, Title: "两个保温杯", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "1999年秋，初二重新分班", POV: "宋晚", ScentLevel: 1.0, WordTarget: 5000,
		EmotionalTarget: "让读者认识'药味'，但还不觉得温暖。是冷的、日常的。",
		KeyDetails: []string{
			"保温杯：深蓝色，旋盖，超市最便宜的那种",
			"宋晚喝药皱眉，江辞喝药像喝水",
			"放学路上化肥厂烟囱，白色烟，味道刺鼻，两人都没捂鼻子",
			"他走在马路对面，隔了五米",
			"她停下系鞋带，他就站在路边看梧桐树——她以为他讨厌她",
			"宋晚小学三年级心脏手术，住院两个月，最好的朋友来一次就不再来了",
			"母亲从来不问父亲什么时候回家——她学会：人走了就不要追",
		},
		Constraints: []string{
			"聚焦此刻的动作和感知，拒绝指向未来的叙述句",
			"所有细节保持在当下经验范围内——不使用命运、预示等全知视角",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "初二，12-13岁，瘦，皮肤偏白，嘴唇颜色浅，喝中药，被叫'药罐子'不辩解，走路不快", POV: true},
			{Name: "江辞", State: "初二，不高，瘦，皮肤偏黄（长期吃药），眼睛安静不飘，不敢看她", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: true, Note: "两人各有一个，超市最便宜的"},
		},
		PlotThreads: []ChapterThread{
			{Title: "药味联结", Status: "progressed"},
			{Title: "宋晚的不追问", Status: "introduced"},
		},
		Foreshadowing: []ChapterShadow{
			{Description: "保温杯在第22章米兰广场作为路人随机物品重现", PlantedChapter: 1, PayoffChapter: 22, Status: "planted"},
		},
		BeatType: "meeting", MonoNoAware: "两个保温杯冒着热气，这是苦的，但还有人一起苦",
	},

	{
		Number: 2, Title: "宝塔路", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "初二上学期，秋天", POV: "宋晚", ScentLevel: 1.0, WordTarget: 5000,
		EmotionalTarget: "第一次温暖。伞。他湿了书包。她没说破他绕路。",
		KeyDetails: []string{
			"下雨，宋晚没带伞，江辞从后面递过来一把黑色旧伞，伞骨是歪的",
			"他走进雨里，书包湿了，没回头",
			"第二天她还伞，仍没说话，但从那天起开始一起走宝塔路",
			"宝塔路两旁全是梧桐树，秋天叶子落一地",
			"宋晚第一次问他的病——他说哮喘，她说心脏",
			"对话很少，但保温杯碰在一起的声音很清晰",
			"宋晚第一次说'苦不苦'——自言自语，他看着她的保温杯想说他习惯了，没说出口",
			"她发现他等她的地方不在顺路上——他在路口多绕了一段，她没说破",
		},
		Constraints: []string{"用环境音代替对话，保温杯碰撞声作为主要交流"},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "开始习惯和他一起走宝塔路，发现他绕路但不说破", POV: true},
			{Name: "江辞", State: "递伞不说一句话，绕路等她，想说'习惯了'但没说出口", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "黑色歪骨伞", FirstApp: true, Note: "旧伞，一根伞骨是歪的，第21章重现"},
			{Name: "保温杯", FirstApp: false, Note: "两人的保温杯碰在一起，药味在梧桐树下汇合"},
		},
		PlotThreads: []ChapterThread{
			{Title: "药味联结", Status: "progressed"},
		},
		Foreshadowing: []ChapterShadow{
			{Description: "歪骨伞在第21章江辞最后一晚重新出现——撑开又合上", PlantedChapter: 2, PayoffChapter: 21, Status: "planted"},
		},
		BeatType: "resonance", MonoNoAware: "他绕了路，她没说破——雨里的宝塔路比平时长",
	},

	{
		Number: 3, Title: "砂锅", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "初二上学期，冬天将至", POV: "宋晚", ScentLevel: 1.0, WordTarget: 8000,
		EmotionalTarget: "他第一次看她很久——因为她说'不觉得难闻'。",
		KeyDetails: []string{
			"宋晚去江辞家借课堂笔记，老小区四楼没电梯，上楼闻到中药味越往上越浓",
			"江辞母亲开门，砂锅在煤气灶上冒白汽——和宋晚家的一模一样，盖子有缺口",
			"宋晚说：'这个味道我闻习惯了，不觉得难闻'",
			"江辞站在门口看了她很久——不是看，是看穿",
			"江辞母亲的手：常年煎药，关节粗大，有烫伤旧疤",
			"母亲无意中提到江辞小学被孤立——'他有怪味'，说完就后悔",
			"基石记忆：小学时的江辞，课间一个人坐在教室里，没人跟他同桌，老师把他安排在角落",
			"那天晚上江辞在房间放《黑色幽默》盗版磁带，音质很差，没听完就关了",
		},
		Constraints: []string{
			"母亲提到被孤立时只一句带过，说完立刻后悔并转移话题",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "第一次去他家，说'不觉得难闻'——这句话改变了一切", POV: true},
			{Name: "江辞", State: "第一次有人说不觉得他的味道难闻，看了她很久", POV: false},
			{Name: "江辞母亲", State: "在煎药，手上烫伤旧疤，无意中提到儿子被孤立", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "砂锅", FirstApp: true, Note: "黑褐色陶罐，盖子有缺口，和宋晚家的一模一样"},
			{Name: "盗版磁带", FirstApp: true, Note: "《黑色幽默》盗版，音质很差"},
			{Name: "保温杯", FirstApp: false, Note: "保温杯在书包侧袋露出半截，靠在鞋柜边沿"},
		},
		PlotThreads: []ChapterThread{
			{Title: "药味联结", Status: "progressed"},
			{Title: "江辞的退缩", Status: "introduced"},
		},
		JayChouSong: "黑色幽默", JayChouUsage: "江辞在房间放盗版磁带，她不知道他在听什么",
		BeatType: "undercurrent", MonoNoAware: "同款砂锅同款缺口——命运早就在两个厨房里同时煮着苦味",
	},

	{
		Number: 4, Title: "两个人的冬天", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "初二冬天", POV: "宋晚+江辞", ScentLevel: 0.85, WordTarget: 7000,
		EmotionalTarget: "他等她回来。准备了七天的那句话。并排走了很短一段路。",
		KeyDetails: []string{
			"宋晚心脏不舒服请假一周，在家躺了七天每天喝药",
			"江辞一个人走宝塔路，发现走路变快了，不用等谁",
			"他走了三天另一条路，第四天又走回宝塔路——另一条路没有梧桐树",
			"她回来，保温杯里是父亲新配的药方，药味不一样，淡了一些",
			"江辞进教室站在她桌子旁边，她抬头",
			"'苦不苦。'——这四个字他准备了七天",
			"'习惯了。'",
			"他在她旁边的空位坐了一分钟，然后回了自己座位",
			"她请假七天，他的保温杯在桌上但没怎么喝——一个人喝药什么都不想",
			"她药味变了，他注意到了，她不知道他注意到了",
		},
		Constraints: []string{"并排场景严格限制在一分钟以内"},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "请假一周后回来，药味变淡了，说'习惯了'", POV: true},
			{Name: "江辞", State: "一个人走了四天另一条路又回来，准备了七天那句'苦不苦'", POV: true},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false, Note: "保温杯不在桌上——在他的桌上，蒸汽还往外冒"},
		},
		PlotThreads: []ChapterThread{
			{Title: "药味联结", Status: "active"},
			{Title: "江辞的退缩", Status: "active"},
		},
		BeatType: "warmth", MonoNoAware: "七天准备三个字，说出来的时候梧桐叶正好掉在他肩上",
	},

	{
		Number: 5, Title: "初三的倒计时", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "初三，2000年下半年", POV: "宋晚+江辞", ScentLevel: 0.7, WordTarget: 5000,
		EmotionalTarget: "毕业照。裙子。风。他在最后一排没看镜头。",
		KeyDetails: []string{
			"中考压力，她在意考去哪个高中，他在意她的药量减了",
			"她对他说想考市重点——城东。初中在城西。他说'好'",
			"毕业照那天她穿蓝裙子，风很大，吹起来时他闻到的苦味已经很淡了",
			"他站在最后一排，她站第二排，快门按下时他没看镜头",
			"那天晚上他在日记本上写了一行字又划掉，划得很重纸都破了——内容永不揭示",
			"她的药量减少是父亲调整的——心脏在好转，他自己查了中药书认出了新药方少了一味苦药",
			"周杰伦刚出道，班里有人抄歌词，他从来不抄",
		},
		Constraints: []string{
			"用纪实笔法写毕业照——风很大、头发吹乱、有人闭眼——还原1990年代毕业照的混乱与自然",
			"划掉的那行字内容永远留白——只描写划痕的力度和纸破裂的细节",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "药量在减，想考市重点，毕业照穿蓝裙子", POV: true},
			{Name: "江辞", State: "注意到她药味在消失，焦虑，毕业照没看镜头，日记上划掉一行字", POV: true},
		},
		Objects: []ChapterObj{
			{Name: "日记本", FirstApp: true, Note: "第一次出现——写了一行字又划掉，纸都破了"},
			{Name: "保温杯", FirstApp: false, Note: "保温杯里已经没有药了——习惯性地伸手去拿"},
		},
		PlotThreads: []ChapterThread{
			{Title: "江辞的退缩", Status: "progressed"},
		},
		Foreshadowing: []ChapterShadow{
			{Description: "日记本在第24章到宋晚手上，她摸到被划破的纸痕但永远不会知道写的是什么", PlantedChapter: 5, PayoffChapter: 24, Status: "planted"},
		},
		BeatType: "first_retreat", MonoNoAware: "毕业照上他没看镜头，她不知道他在看她",
	},

	{
		Number: 6, Title: "信", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "初中毕业，2001年夏天", POV: "宋晚", ScentLevel: 0.6, WordTarget: 8000,
		EmotionalTarget: "读者知道这是写给她的。她不知道。",
		KeyDetails: []string{
			"毕业，宋晚收拾书包发现里面有一封信，没贴邮票没写名字，白信封折得很整齐",
			"信里一句话：'等我病好了，我跟你去意大利。'",
			"背面是一张药方——手写的，字很小很工整",
			"她不知道是谁写的，以为是写给别人的错放进她书包，收起来了，没问任何人",
			"意大利——她有一次在宝塔路上随口说的，自己都忘了说过",
			"药方是加减方：比他的少两味，减一味加一味，是按她的体质调的",
			"他是给她备的——等冬天发作的时候用，她没注意到",
			"这封信她一直留着，压在抽屉最底层，后来放进大学行李箱，后来放进婚后书房",
		},
		Constraints: []string{
			"她困惑但不多想——收信的动作自然流畅，继续做自己的事——困惑本身即是情感状态",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "初中毕业，收到信但以为不是写给她的，收起来了", POV: true},
			{Name: "江辞", State: "偷偷把信放进她书包（隐含，不直接写）", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "信与药方", FirstApp: true, Note: "全书最重要伏笔——正面一句话，背面药方"},
			{Name: "保温杯", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "药味联结", Status: "progressed"},
		},
		Foreshadowing: []ChapterShadow{
			{Description: "信封药方在第23章重读——她终于看清背面是他为她调的方子", PlantedChapter: 6, PayoffChapter: 23, Status: "planted"},
		},
		BeatType: "undercurrent", MonoNoAware: "一封信压在抽屉最底层，正面是意大利，背面是她不知道的药方",
	},

	{
		Number: 7, Title: "同一所学校，不同的班", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "高一开学，2001年秋", POV: "宋晚+江辞", ScentLevel: 0.55, WordTarget: 6000,
		EmotionalTarget: "开始变淡。两种生活在同一栋楼里分岔。第一次退缩。",
		KeyDetails: []string{
			"都考进市重点，不在一个班，她在三班他在七班，不在同一层楼",
			"宋晚新班级没人知道她生过病，同桌问她要不要去小卖部，她说好",
			"江辞哮喘加重了，激素药让他开始浮肿，脸圆了一圈，更沉默了",
			"他不再喝保温杯里的药了——改用矿泉水瓶装，没人注意到",
			"课间操宋晚来七班还课堂笔记，站在走廊门口——他在教室里隔了十几排课桌",
			"'笔记还你。' '嗯。' '你们班课表和我们不一样。' '嗯。'",
			"她等了一秒他没继续，她说'那我走了'——第一次退缩：不是她退缩，是他没有挽留",
			"她的课堂笔记上有她的字迹，他把那几页翻了很多遍，纸边都毛了",
		},
		Constraints: []string{
			"用触觉/视觉细节暗示好感，不直接写内心活动",
			"宋晚只因为还笔记才出现在江辞附近，不主动找话题",
			"通过细节让读者自己发现江辞换了容器，不做心理描写解释",
			"两人的空间关系保持在垂直距离上——她在楼下他在楼上，同一栋楼但不相遇",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "高一三班，第一次和别人一起走不是宝塔路的路，去还笔记", POV: true},
			{Name: "江辞", State: "高七班，哮喘加重，激素脸肿，改用矿泉水瓶装药，翻她笔记纸边都毛了", POV: true},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false, Note: "改用矿泉水瓶装——不再喝保温杯里的药了"},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "江辞的退缩", Status: "progressed"},
			{Title: "宋晚的不追问", Status: "active"},
		},
		JayChouSong: "回到过去", JayChouUsage: "课间操广播站放，他在走廊尽头远远看见她和新同学下楼",
		BeatType: "first_retreat", MonoNoAware: "同一栋楼，他在楼上她在楼下——课间操只有七分钟，不够从七班走到三班",
	},

	{
		Number: 8, Title: "八百米", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "高一下学期，2002年春", POV: "宋晚+江辞", ScentLevel: 0.0, WordTarget: 6000,
		EmotionalTarget: "她跑完了。他关窗了。这是上卷最痛的一章。",
		KeyDetails: []string{
			"体育课，宋晚第一次跑完八百米——小学初中体育课都坐在操场边",
			"跑到六百米时喘不上气但没有绞痛，最后两百米闭着眼睛跑完",
			"过了终点线她愣住了——第一个想告诉的人是江辞",
			"她跑到七班教室，他在最后一排面前放着雾化器，脸上浮肿还没消",
			"'我跑完了！'——汗湿的头发，通红的脸，没有喘不上气的样子",
			"他闻了一下——她身上彻底没有药味了",
			"'嗯。' '你听到了没有——我跑完了！' '听到了。'",
			"她还在笑等着他说点什么，他没说",
			"她从门口跑进来带了一阵风，风里有她洗发水的味道，没有苦味",
			"广播站在放《晴天》，他把窗关了",
			"她走了以后他把雾化器放下，在空无一人的教室里坐了很久",
			"第二次退缩——不是他拒绝了她，是他让她走了，比拒绝更远",
		},
		Constraints: []string{
			"这一章不能过度渲染——她的喜悦是真的，他的沉默也是真的，两个真的东西撞在一起",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "跑完八百米，满头大汗冲去找他——身上彻底没有药味了", POV: true},
			{Name: "江辞", State: "闻到她没有药味了，关窗，让她走——第二次退缩", POV: true},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "江辞的退缩", Status: "progressed"},
			{Title: "药味联结", Status: "progressed"},
		},
		JayChouSong: "晴天", JayChouUsage: "广播站放《晴天》，他把窗关了——他是被一首歌砸中的，不是自己去听的",
		BeatType: "decisive_miss", MonoNoAware: "药味散了，她没问为什么——风里只剩洗发水的味道",
	},

	{
		Number: 9, Title: "他决定退出", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "高二", POV: "江辞", ScentLevel: 0.0, WordTarget: 5000,
		EmotionalTarget: "不是决定的瞬间——是承认的瞬间。从'decision'变成'confession'。",
		KeyDetails: []string{
			"她约他去图书馆，他说要复习——第一次主动拒绝",
			"她等他放学，他说你先走——她走了，他在身后看着她的背影",
			"她没有再约他——她接受了他不再等她",
			"没有我她也能走——她可以跑完八百米，可以一个人回家，有人在小卖部一起走",
			"那天晚上他在日记本上写了三行字：",
			"'她好了。' '我的任务完成了。' '我会学着放弃你 / 是因为我太爱你'",
			"合上日记——这不是一个决定，是承认。他不是'决定退出'，而是'承认自己已经在退了'",
			"三次退缩横跨高二上学期，不是一天发生的，是一点点发生的",
			"'沉默地接受对方的消失'比争吵更不可逆",
		},
		Constraints: []string{
			"不要写他'泪流满面'——他合上日记，关灯，躺下，呼吸声很重",
		},
		Characters: []ChapterChar{
			{Name: "江辞", State: "三次退缩完成，在日记上写三行字——承认退出", POV: true},
			{Name: "宋晚", State: "她不再约他了，接受了——不是愤怒，是接受", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "日记本", FirstApp: false, Note: "第二次出现——三行字，第三行是《安静》歌词"},
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "江辞的退缩", Status: "resolved"},
			{Title: "宋晚的不追问", Status: "progressed"},
		},
		JayChouSong: "安静", JayChouUsage: "日记本上那句歌词——第24章她认出是因为高中广播站同一天放过",
		BeatType: "second_retreat", MonoNoAware: "日记本合上的动作很轻，像合上一扇不打算再开的门",
	},

	{
		Number: 10, Title: "苏念北的眼睛", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "高二", POV: "苏念北", ScentLevel: 0.0, WordTarget: 6000,
		EmotionalTarget: "让读者知道江辞在想什么——通过苏念北。",
		KeyDetails: []string{
			"苏念北是江辞发小——看过他半夜哮喘发作，看过他被叫'猪头'，看过他把'怪味'刻在课桌下",
			"苏念北发现江辞在躲一个人——'三班那个女生，你以前天天等她'",
			"'她在变好。我会拖慢她。'",
			"苏念北想说'你他妈问过她吗'——但他没说，江辞的表情不是悲伤，是像在说自己已经死了的人",
			"苏念北去三班门口远远看了一眼宋晚——她在和一个女生笑着翻课外书，脸上干干净净",
			"他回到江辞座位上，把mp3耳机拔了，说了一个字：'走。' '打球。'",
			"苏念北没说'我懂了'，他说的是'打球'——这是江辞有生以来第一次有人对他的决定说'打球'",
			"苏念北没有去找宋晚——他尊重江辞的决定，尽管他知道这个决定是错的",
			"暗线确立：苏念北成为唯一知道江辞真实想法的人，但他答应自己不会替江辞说——除非有一天必须说",
		},
		Constraints: []string{
			"苏念北不是圣人——他帮江辞捡过书是因为发小，不是因为他'特别善良'",
		},
		Characters: []ChapterChar{
			{Name: "苏念北", State: "发小，发现江辞在躲宋晚，说'打球'——唯一知道真相的人", POV: true},
			{Name: "江辞", State: "对苏念北说出真实想法：'她在变好，我会拖慢她'", POV: false},
			{Name: "宋晚", State: "在教室和同学笑着翻课外书——从苏念北的远处视角", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "苏念北的契约", Status: "introduced"},
		},
		JayChouSong: "以父之名", JayChouUsage: "江辞在听——'他不是在听歌，是用更大的声音盖住脑子里的声音'",
		BeatType: "undercurrent", MonoNoAware: "苏念北拔掉耳机说'打球'——这是江辞有生以来第一次有人对他的决定说'打球'",
	},

	{
		Number: 11, Title: "高三的走廊", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "高三，2004年", POV: "宋晚", ScentLevel: 0.0, WordTarget: 10000,
		EmotionalTarget: "最后一次机会。两个人都没走过去。",
		KeyDetails: []string{
			"高三，教室灯从早上六点亮到晚上十点，她很久没去过七班了",
			"某天晚自习前宋晚去办公室交作业，路过七班门口",
			"江辞在走廊尽头靠着栏杆——一个人",
			"她远远站着——他没看到她，或者说他在看另一个方向",
			"她转身走了——这是最后一次，她在走廊这一头他在那一头，谁都没有走过去",
			"走廊长度约五十米——初中宝塔路上隔了五米，现在是五十米",
			"她没有问'你是不是在躲我'——因为她不需要问了",
			"他也没有说'不是'——因为他骗不了她了",
		},
		Constraints: []string{
			"这一章几乎没有对话——两个人在走廊两端的姿势",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "路过七班，远远看见他在走廊尽头，转身走了——不需要再问了", POV: true},
			{Name: "江辞", State: "在走廊尽头靠着栏杆，没看到她或者假装没看到", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		JayChouSong: "搁浅", JayChouUsage: "那天晚上他在宿舍听——'我只能永远读着对白 / 读着我给你的伤害'",
		BeatType: "pretend_normal", MonoNoAware: "走廊五十米，谁都没有走过去——从五米到五十米，时间把距离拉长了十倍",
	},

	{
		Number: 12, Title: "高考后的分岔", Volume: "上卷·苦香", VolumeNum: 1,
		TimeLabel: "高考后，2004年夏", POV: "宋晚", ScentLevel: 0.0, WordTarget: 12000,
		EmotionalTarget: "上卷结束。她回头他躲在柱子后面。两个人都不知道对方在做什么。",
		KeyDetails: []string{
			"宋晚考上南京，江辞留在徐州",
			"离开那天早上七点，大巴车停在客运站",
			"她一个人拖着行李箱，回头看了一眼进站口的安检门——没有人",
			"上车靠窗位置，书包抱在膝盖上",
			"候车室的柱子后面，江辞穿着黑色外套站着——他没走到窗前，没招手，没让她看见",
			"车站便利店在放《轨迹》——他没听完，车开了他就走了",
			"她不知道他来，她更不知道他不知道——她刚才回头的那一眼，是真的在等他",
			"上卷末句：两个人都没走。两个人都以为只有自己在走。",
		},
		Constraints: []string{
			"不要在最后一句话加'那年她不知道'这类全知视角",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "去南京上大学，在车站回头看了一眼——是在等他", POV: true},
			{Name: "江辞", State: "穿着黑色外套站在柱子后面，走了——他以为她只是看了一眼", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "车站错过", Status: "introduced"},
		},
		JayChouSong: "轨迹", JayChouUsage: "便利店在放，路过的，不是听的——'我会发着呆然后忘记你'——他没做到",
		BeatType: "separate_lives", MonoNoAware: "柱子后面的人没走到窗前——她回头的那一眼，是真的在等他",
	},

	// ═══════════════════════════════════════════════════════
	// 中卷 · 散了（9章）
	// ═══════════════════════════════════════════════════════

	{
		Number: 13, Title: "南京的新生活", Volume: "中卷·散了", VolumeNum: 2,
		TimeLabel: "大一，2004-2005年", POV: "宋晚", ScentLevel: 0.6, WordTarget: 5000,
		EmotionalTarget: "她在往前走。他留在原地。读者比她知道得多。",
		KeyDetails: []string{
			"宋晚在大学彻底停药，医生说她不需要再喝中药了",
			"她把保温杯收进行李箱最下面——室友问是什么，她说'以前用的'",
			"第一次有人问'你身上怎么没有味道'——她说'我一直没有啊'，说完没想，继续涂护手霜",
			"交第一个男朋友——篮球队的，健康运动型，嘴里有薄荷糖味道，干净没有苦味",
			"她闭上眼睛的时候脑子里是空的——没有想起任何人",
			"给江辞发消息：'我好了！真的好了！'——措辞和节奏和高中八百米那天一样，七年了没变过",
			"江辞回：'嗯。'——她看到这个字，锁屏了",
		},
		Constraints: []string{
			"不要写'她偶尔会想到江辞'——不会，她已经忘了",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "停药，收保温杯，交篮球队男友，忘了药味", POV: true},
			{Name: "江辞", State: "收到她消息回'嗯'——他还在原地（隐含，不直接出场）", POV: false},
			{Name: "陈凛", State: "篮球队男友，健康、薄荷糖——是'健康'的具象化", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false, Note: "被她收进行李箱最下面——'以前用的'"},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "宋晚的不追问", Status: "progressed"},
		},
		JayChouSong: "七里香", JayChouUsage: "室友在放，整层楼跟着唱，她没有——身体比意识诚实",
		BeatType: "separate_lives", MonoNoAware: "保温杯收进行李箱最下面，室友问是什么，她说'以前用的'",
	},

	{
		Number: 14, Title: "徐州的冬天", Volume: "中卷·散了", VolumeNum: 2,
		TimeLabel: "大学期间", POV: "江辞", ScentLevel: 0.6, WordTarget: 8000,
		EmotionalTarget: "他的日常。急诊室。朋友圈。'这样也挺好。'",
		KeyDetails: []string{
			"师范学校在老城区，宿舍六人间，他在靠窗下铺，床头放着雾化器",
			"室友习惯了半夜被他的喘息声吵醒，有人在床头给他备了一瓶水",
			"深夜哮喘发作，一个人打车去急诊——护士认识他，不需要登记",
			"急诊室的钟是坏的，永远停在凌晨三点——他每次去看都是凌晨三点",
			"输液室里翻手机——她朋友圈更新了照片：她和朋友吃火锅，笑得很开心，围巾红色",
			"他看了两秒，锁屏，手机放进枕头底下",
			"然后他想到——她再也不用在冬天的凌晨被送进急诊了",
			"'这样也挺好。'——他是认真的，没有任何讽刺，这是他坚持了五年的信念的唯一回报",
			"护士之一是他的初中同学——不知道他认识宋晚，没人知道",
		},
		Constraints: []string{
			"'这样也挺好'是认真的——不能有讽刺",
		},
		Characters: []ChapterChar{
			{Name: "江辞", State: "急诊室常客，看到她朋友圈火锅照片，说'这样也挺好'", POV: true},
			{Name: "宋晚", State: "不在场——通过朋友圈照片被看到", POV: false},
			{Name: "王海", State: "室友，习惯了他的喘息声，在床头放一瓶水", POV: false},
			{Name: "林晓", State: "急诊室护士，初中同学——认出了孤独", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		JayChouSong: "世界末日", JayChouUsage: "输液室里手机在播——'想哭来试探自己麻痹了没'——他关了屏幕",
		BeatType: "separate_lives", MonoNoAware: "急诊室的钟永远停在凌晨三点——他每次去看都是凌晨三点",
	},

	{
		Number: 15, Title: "苏念北来找他", Volume: "中卷·散了", VolumeNum: 2,
		TimeLabel: "大三", POV: "苏念北", ScentLevel: 0.6, WordTarget: 6000,
		EmotionalTarget: "苏念北确认——江辞不会主动。他决定以后替他说。",
		KeyDetails: []string{
			"苏念北在苏州读书，来徐州看江辞",
			"宿舍，江辞去打开水，苏念北坐在他床上等——翻开桌上书，夹着一张照片",
			"照片上宋晚在高中走廊上的背影——三班门口，穿校服，头发扎起来，往外走",
			"不是偷拍——是高三毕业那天远远用手机拍的，像素很差",
			"江辞回来了，苏念北说：'你去找她。' '她不需要我了。' '你问过她吗。'",
			"江辞没有回答——把书合上，照片翻扣在桌上",
			"苏念北没有再说话——问了两次，一次确认一次给时间，第三次就多余了",
			"但他决定了一件事——如果有一天需要，替他说",
		},
		Constraints: []string{
			"苏念北没有说第三次——两次够了",
		},
		Characters: []ChapterChar{
			{Name: "苏念北", State: "来徐州，发现照片，问了两遍，决定'以后替他说'", POV: true},
			{Name: "江辞", State: "去打开水，照片被翻到，说'她不需要我了'，把照片翻扣", POV: false},
			{Name: "宋晚", State: "不在场——在照片里，走廊上的背影", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "照片（走廊背影）", FirstApp: true, Note: "高三毕业拍的，存了四年，夹在书里"},
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "苏念北的契约", Status: "progressed"},
		},
		JayChouSong: "借口", JayChouUsage: "床上mp3正在充电，屏幕显示最近播放——'请不要把分手当作你的请求'",
		BeatType: "undercurrent", MonoNoAware: "照片夹在书里四年，像素很差，背影的校服皱了一角",
	},

	{
		Number: 16, Title: "她忘了味道", Volume: "中卷·散了", VolumeNum: 2,
		TimeLabel: "大三或大四", POV: "宋晚", ScentLevel: 0.6, WordTarget: 5000,
		EmotionalTarget: "全书最安静的章节。读者一个人记得。整章不出现'江辞'两个字。",
		KeyDetails: []string{
			"宋晚的某一天——早上起床，坐地铁去新街口，见一个朋友，吃饭，一个人走回地铁站",
			"路过一间中药房——很小的店面，门口晒着当归和枸杞，药味从半开玻璃门飘出来",
			"苦的，热苦热苦的",
			"她站了一秒",
			"然后走了",
			"没想起来",
			"药房隔壁是奶茶店，甜味和苦味叠在一起——她闻不出来，因为她忘了那个味道",
			"晚上回宿舍，洗漱，看了一集电视剧，关灯，睡觉",
		},
		Constraints: []string{
			"整章不出现'江辞'两个字",
			"不能写'她几乎想起来了'——她没有几乎",
			"不能写心理活动——就是她的一天",
			"不要写中药房有什么特别的——就是一个普通的中药房",
			"她站的那一秒可能是因为累了、鞋带松了、等红灯——读者永远不知道",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "普通的一天，路过中药房，站了一秒，走了，没想起来", POV: true},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		JayChouSong: "东风破", JayChouUsage: "路边音像店在放——'岁月在墙上剥落看见小时候'——她没有往音像店方向看",
		BeatType: "look_back", MonoNoAware: "路过中药房站了一秒，什么也没想起来——隔壁奶茶店的甜味盖住了一切",
	},

	{
		Number: 17, Title: "大学最后的夏天", Volume: "中卷·散了", VolumeNum: 2,
		TimeLabel: "大四毕业", POV: "宋晚+江辞", ScentLevel: 0.6, WordTarget: 6000,
		EmotionalTarget: "宝塔路错过——两个人走同一条路隔了几个小时。",
		KeyDetails: []string{
			"宋晚和篮球队男友分手——他在看台上说'你不爱我'，她也确实没说过那三个字",
			"她一个人回苏北——大巴车上在放一首很旧的歌，有人跟着哼，她没有",
			"路过宝塔路——梧桐树还在，她透过车窗看了一眼，想到江辞，但只是'想到'，没有联系",
			"江辞在同一天下午走了同一段宝塔路——他在县中学当老师，带初二物理",
			"下课回家从宝塔路走过——低头走，没看梧桐树",
			"两个人走同一条路，隔了几个小时，隔了各自不知道的几年",
			"如果江辞抬头。如果她发了消息。如果。",
		},
		Constraints: []string{
			"不要写太多的'如果'——三个已经够多了",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "和篮球队男友分手，回苏北，从车窗看到宝塔路，想到江辞", POV: true},
			{Name: "江辞", State: "在县中学教初二物理，下课走宝塔路，低头走没看梧桐树", POV: true},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "宝塔路错过", Status: "introduced"},
		},
		JayChouSong: "一路向北", JayChouUsage: "大巴车上有人放——'我一路向北离开有你的季节'——讽刺的是她一路向北回到了有他的地方",
		BeatType: "separate_lives", MonoNoAware: "两个人走同一条路，隔了几个小时，隔了各自不知道的几年",
	},

	{
		Number: 18, Title: "宋晚结婚", Volume: "中卷·散了", VolumeNum: 2,
		TimeLabel: "毕业后，约2011年", POV: "宋晚+江辞", ScentLevel: 0.6, WordTarget: 6000,
		EmotionalTarget: "他的缺席。他的存在。五米（宝塔路）→ 四十米（婚礼）。",
		KeyDetails: []string{
			"宋晚考上公务员，和条件合适的男人结婚——婚礼在酒店办，不大",
			"江辞在同学群里看到请帖——选了'不参加'，手机屏幕的光暗了",
			"他给苏念北发消息：'帮我带个红包。不要写名字。'",
			"苏念北在婚礼上把红包放签到台——宋晚看到红包问是谁的，苏念北说：'一个同学。'",
			"新郎牵着她走进宴会厅——她回头看了签到台一眼，然后继续走",
			"江辞站在酒店对面街上——四十米外，雨开始下了",
			"他淋了半场婚礼的雨——哮喘犯了",
			"苏念北出来找他：'你在干什么。'——'我没带伞。'",
			"和初二那年一样——他也没带伞，但这次没人递伞给他",
			"红包里刚好是他一个月工资——苏念北知道，宋晚不知道",
		},
		Constraints: []string{
			"不要写她婚礼誓言的内容——不重要，重要的话都在外面淋雨",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "结婚，回头看签到台，继续走——和高中回头看他一样", POV: true},
			{Name: "江辞", State: "在酒店对面街上淋雨，说'我没带伞'——和初二一样但没人递伞", POV: true},
			{Name: "苏念北", State: "替江辞带红包——'一个同学'，出来找他", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "婚礼的雨", Status: "introduced"},
			{Title: "苏念北的契约", Status: "progressed"},
		},
		JayChouSong: "说好的幸福呢", JayChouUsage: "酒店里传出音乐——新人在放。他没听到。雨太大了。",
		BeatType: "decisive_miss", MonoNoAware: "他在酒店对面淋雨——和初二那年一样没带伞，但这次没人递伞给他",
	},

	{
		Number: 19, Title: "药盒", Volume: "中卷·散了", VolumeNum: 2,
		TimeLabel: "婚后某年，约2012年", POV: "宋晚+江辞", ScentLevel: 0.6, WordTarget: 6000,
		EmotionalTarget: "两个'不能说的秘密'同时存在。",
		KeyDetails: []string{
			"宋晚听说江辞身体越来越差——托人带了一盒进口药回去",
			"没有署名——不是忘了，是她不知道以什么身份署名",
			"江辞收到——放在床头柜上",
			"放了六年，没拆",
			"他以为'这世界上还在乎我的人只有苏念北了'",
			"他不知道——她不知道他不知道",
		},
		Constraints: []string{
			"她为什么不署名——不是忘了，这段心理不超过三行",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "听说他身体差，托人带药，没有署名", POV: true},
			{Name: "江辞", State: "收到药，放床头六年没拆——以为是苏念北送的", POV: true},
		},
		Objects: []ChapterObj{
			{Name: "药盒", FirstApp: true, Note: "放了六年没拆——他以为是苏念北送的"},
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "药盒误信", Status: "introduced"},
		},
		JayChouSong: "不能说的秘密", JayChouUsage: "只用歌名——歌名本身就是全书主题",
		BeatType: "separate_lives", MonoNoAware: "药盒放了六年没拆——他以为是苏念北送的，她没署名",
	},

	{
		Number: 20, Title: "宋晚离婚", Volume: "中卷·散了", VolumeNum: 2,
		TimeLabel: "婚后第四年，约2016年", POV: "宋晚", ScentLevel: 0.6, WordTarget: 12000,
		EmotionalTarget: "身体记忆触发。中卷最重要章节。动作先于意识。",
		KeyDetails: []string{
			"婚姻维持四年，没有孩子，对方出轨——细节不重要，她哭了两次就不再哭了",
			"离婚协议签得很利索——房子归对方，车归对方，她带走两个行李箱和初中那封信",
			"一个人在出租屋里躺了三天——三十一岁，公务员工作还在",
			"第三天晚上隔壁新搬来的租户在煮药——中药味穿过隔断墙",
			"她躺在床上，右手按住了左胸口——动作非常自然",
			"然后她愣住了——她在干什么？",
			"动作先于意识——她没有在等任何人，但闻到药味时身体自动做了它做了二十年的动作",
			"然后想到隔壁有人在煮药——然后想到江辞",
			"不是'突然想起'——是安静的、缓慢的，像一个人站在路边认出了一棵梧桐树",
			"她翻到手机里他的微信——上一次聊天：三年前的新年快乐",
			"她把手机翻扣在床上——和江辞高中翻扣照片一模一样",
		},
		Constraints: []string{
			"不要写她哭了——不要写她发消息——她打开对话框，锁屏，翻扣手机",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "离婚后在出租屋，闻到隔壁药味，右手按胸口——动作先于意识", POV: true},
			{Name: "江辞", State: "不在场——被她的身体记忆触发", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "信与药方", FirstApp: false, Note: "离婚时她带走两个行李箱，初中那封信压在箱子最下面"},
			{Name: "保温杯", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "宋晚的不追问", Status: "resolved"},
		},
		Foreshadowing: []ChapterShadow{
			{Description: "身体记忆——右手按胸口在第25章做最后一次（已经不疼了）", PlantedChapter: 20, PayoffChapter: 25, Status: "planted"},
		},
		JayChouSong: "珊瑚海", JayChouUsage: "手机自动播放——'海鸟跟鱼相爱 / 只是一场意外'——她按了暂停",
		BeatType: "look_back", MonoNoAware: "隔壁煮药的味道穿过隔断墙——她的手先于意识按住了胸口",
	},

	{
		Number: 21, Title: "江辞的最后一个冬天", Volume: "中卷·散了", VolumeNum: 2,
		TimeLabel: "三十四岁，约2016年", POV: "江辞", ScentLevel: 0.6, WordTarget: 6000,
		EmotionalTarget: "中卷结束。他的世界整理完毕。他准备好了离开。她刚刚发现自己的从没离开过。",
		KeyDetails: []string{
			"哮喘恶化成肺心病——请了长假，回到宝塔路旧房子",
			"把初中那两年和宋晚有关的东西翻出来——她的照片、她抄的笔记（纸边早已翻毛）、盗版磁带、歪骨伞",
			"枕头底下压着她的药方——初三那年找她父亲抄的",
			"母亲每天还在煎药——砂锅还是那个，缺口还在",
			"'妈，不用煎了。'——母亲还是煎了，放在他床头，他没喝，药凉了，母亲倒掉，第二天重新煎",
			"某天晚上把一些东西收进铁盒子——点燃",
			"苏念北后来没找到那个铁盒子——不知道烧了什么——宋晚也不知道——可能是照片、磁带、日记里撕掉的某一页——可能什么都不是",
			"他找到那把歪伞骨的伞，撑开，又合上——放在墙角——一个她以后也不会看见的地方",
			"随身听坏了很久，录音机吃带子——他把磁带绕回去，绕的时候手很稳",
		},
		Constraints: []string{
			"不要写他在枕头底下压着药方时'流下了眼泪'",
			"铁盒子里是什么——永不揭示",
		},
		Characters: []ChapterChar{
			{Name: "江辞", State: "肺心病晚期，回宝塔路旧房子，翻旧东西，烧铁盒子", POV: true},
			{Name: "江辞母亲", State: "还在煎药——'还是煎了'——以后也还会煎，只是没有人喝了", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "黑色歪骨伞", FirstApp: false, LastApp: true, Note: "撑开又合上，放在墙角——一个她以后也不会看见的地方"},
			{Name: "铁盒子", FirstApp: true, LastApp: true, Note: "烧掉了——不知道里面是什么，永不揭示"},
			{Name: "盗版磁带", FirstApp: false, LastApp: true, Note: "绕回去——绕的时候手很稳"},
			{Name: "砂锅", FirstApp: false, Note: "还在煎药，母亲倒掉又重新煎"},
			{Name: "信与药方", FirstApp: false, Note: "初三那年找她父亲抄的药方——压在枕头底下——她永远不知道"},
			{Name: "保温杯", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "婚礼的雨", Status: "progressed"},
		},
		Foreshadowing: []ChapterShadow{
			{Description: "歪骨伞在第21章江辞最后一晚重新出现——撑开又合上", PlantedChapter: 2, PayoffChapter: 21, Status: "resolved"},
		},
		JayChouSong: "夜曲", JayChouUsage: "花的断断续续的声音——'为你弹奏肖邦的夜曲 / 纪念我死去的爱情'——录音机吃带子，他花了四十分钟绕回去",
		BeatType: "second_retreat", MonoNoAware: "歪骨伞撑开又合上，放在墙角——一个她以后也不会看见的地方",
	},

	// ═══════════════════════════════════════════════════════
	// 下卷 · 回响（4章）
	// ═══════════════════════════════════════════════════════

	{
		Number: 22, Title: "米兰大教堂", Volume: "下卷·回响", VolumeNum: 3,
		TimeLabel: "约2017年，离婚后出国旅行", POV: "宋晚", ScentLevel: 1.0, WordTarget: 10000,
		EmotionalTarget: "全书情绪最高点。击穿。只有动作，没有心理描写。极短句子。没有形容词。",
		KeyDetails: []string{
			"她离婚后一个人去欧洲——罗马、佛罗伦萨、威尼斯——都没想起他",
			"米兰大教堂——广场上一群鸽子，她站在教堂正面抬头看尖塔，钟声响了",
			"鸽子呼啦啦飞起来",
			"她闻到一股中药味——苦香苦香的，像煮了一下午的砂锅，像初二那年他家里飘出来的味道",
			"她站住了——转了一圈，两圈，三圈——周围是欧洲的石头建筑和不同肤色的人群",
			"她用中文喊了一声：'江辞。'——没人应答",
			"鸽子落回地面，风停了，味道渐渐淡了——像从来没出现过",
			"味道来源：广场另一侧石柱旁边，有人刚拧开了一个深蓝色的保温杯——风把味道吹了二十米",
			"她靠着石柱站了很久——风又吹过来干干净净——鸽子教堂天空——什么都没了",
			"她掏出手机打开和他的对话框——上一次聊天三年前的新年快乐",
			"她打了四个字：'你在哪呢。'——没发送",
			"她靠着石柱继续站着——米兰大教堂是一个错误的地点——她想找的人和她之间不是一万公里，是时间",
		},
		Constraints: []string{
			"这一章没有周杰伦——没有背景音乐——他不在 = 歌不在",
			"不能写她哭了——不能写'她终于明白'——不能写内心——只是动作",
			"不能写'她几乎想起来了'——没有心理描写",
			"味道来源是客观事件——路人的保温杯——不能写成幻觉",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "在米兰大教堂广场闻到中药味，转三圈，喊'江辞'，打四个字没发送", POV: true},
			{Name: "江辞", State: "不在场——已经走了，但药味回来了", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false, LastApp: true, Note: "路人拧开的——风把味道吹了二十米——从两个人的信物变成陌生人的随机物品"},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "米兰味道", Status: "resolved"},
			{Title: "药味联结", Status: "resolved"},
		},
	Foreshadowing: []ChapterShadow{
		{Description: "保温杯在第22章米兰广场作为路人随机物品重现", PlantedChapter: 1, PayoffChapter: 22, Status: "resolved"},
	},
		BeatType: "look_back", MonoNoAware: "米兰广场上她转了三圈，喊了一声没人应答的名字——味道来自路人拧开的保温杯",
	},

	{
		Number: 23, Title: "药方", Volume: "下卷·回响", VolumeNum: 3,
		TimeLabel: "约2017年，回国后", POV: "宋晚", ScentLevel: 0.7, WordTarget: 12000,
		EmotionalTarget: "两个事实同时击中。她才知道。",
		KeyDetails: []string{
			"回国，回到苏北",
			"翻到初中那封信——十几年了，纸已经起毛，信封还是白的",
			"正面：'等我病好了，我跟你去意大利。' 背面是药方——这次她仔细看了",
			"比他的药方少一味苦药，多一味温补——不是他的，是按她的体质调的",
			"他十六岁那年去她父亲那里抄了她的方子——自己加减——藏了十几年",
			"顺着信封上的地址去找他——老小区四楼，没有电梯",
			"江辞母亲开门——手上有烫伤的旧疤——和初三那年一模一样",
			"砂锅还在煤气灶上——但灶是凉的",
			"'江辞去年秋天走了。'——四个字",
			"母亲：'走的时候枕头底下压着一张药方。是你的。'",
			"两个事实同时击中她：他爱了她一辈子——她已经失去他了",
			"她把药方折好放进手机壳里",
		},
		Constraints: []string{
			"不要写'她终于哭了'——不要写大段心理活动——她坐下、起身、接东西、放好",
			"母亲的开场白非常短——四个字可以了，母亲沉默像她的儿子",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "回国，重读信和药方——这次看懂了，去找他，知道他已经走了", POV: true},
			{Name: "江辞母亲", State: "开门，手上有旧疤，砂锅灶是凉的，说'去年秋天走了'，给她药方", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "信与药方", FirstApp: false, LastApp: true, Note: "她终于看清了背面——他十六岁那年为她调的方子"},
			{Name: "砂锅", FirstApp: false, LastApp: true, Note: "灶是凉的——母亲停止煎药的时刻"},
			{Name: "保温杯", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "药盒误信", Status: "progressed"},
		},
		Foreshadowing: []ChapterShadow{
			{Description: "信封药方在第23章重读——她终于看清背面是他为她调的方子", PlantedChapter: 6, PayoffChapter: 23, Status: "resolved"},
		},
		JayChouSong: "开不了口", JayChouUsage: "只用歌名——不是哪句歌词——'开不了口'四个字是他一生的判词，也是她的",
		BeatType: "release", MonoNoAware: "砂锅还在煤气灶上，灶是凉的——母亲停止煎药的那个早晨",
	},

	{
		Number: 24, Title: "苏念北的信", Volume: "下卷·回响", VolumeNum: 3,
		TimeLabel: "同一个月", POV: "宋晚", ScentLevel: 0.7, WordTarget: 6000,
		EmotionalTarget: "所有认知鸿沟填平 + 道德完成。'你哪怕问过我一次呢。'",
		KeyDetails: []string{
			"苏念北来找她，带着江辞高中的信——只有一句话：'你的药味没了。我该走了。'",
			"第一段（苏念北说）：车站在柱子后面送她的事——她回头看的那一眼他看到了——婚礼那天他在酒店对面淋雨",
			"她听完没说话——很久——'他后来过的好不好。'",
			"第二段（苏念北犹豫之后）：回宝塔路旧房子——烧了一些东西——那盒药放了六年没拆，以为不是她送的",
			"她把那盒药的包装拿起来——擦了一下——六年了，没拆——一句话都不用说",
			"第三段（她自己翻到的）：那本高中日记——翻到高二那年——三行字——最后一行是《安静》歌词",
			"她认识这句歌词——不是因为江辞告诉过她——是因为高中广播站放过这首歌——那天她在走廊上他在教室里——同一首歌",
			"'我不知道。' '我不知道他那天在教室里。我不知道他觉得我会拖慢我。我不知道他去过车站。我不知道他去过婚礼。我不知道。'",
			"'我什么都不知道。'",
			"'他知道吗——我回头是在等他。他知道吗。他知不知道。'——苏念北没有回答",
			"她拿着盒子下楼——上车——雨刮器动了一下",
			"她忽然想——你哪怕问过我一次呢——不是对着任何人——方向盘前的陈述",
		},
		Constraints: []string{
			"苏念北不要长篇独白——他说几句话，被她的问题引出下一段——保持对话节奏",
			"保留苏念北不知道的事——他不知道江辞烧了什么",
			"'我什么都不知道'——不是指责，是陈述",
			"车里那句话——不是哭诉——方向盘前、一个人、陈述句",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "从苏念北口中知道一切——'我什么都不知道'——在车里说'你哪怕问过我一次呢'", POV: true},
			{Name: "苏念北", State: "三段式释放信息——完成等待十四年的叙事契约", POV: false},
		},
		Objects: []ChapterObj{
			{Name: "药盒", FirstApp: false, LastApp: true, Note: "她认出包装——六年，没拆——一句话都不用说"},
			{Name: "日记本", FirstApp: false, LastApp: true, Note: "她翻到高二那页——认出《安静》歌词——把日记放进自己书包里"},
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		PlotThreads: []ChapterThread{
			{Title: "苏念北的契约", Status: "resolved"},
			{Title: "车站错过", Status: "resolved"},
			{Title: "宝塔路错过", Status: "resolved"},
			{Title: "婚礼的雨", Status: "resolved"},
			{Title: "药盒误信", Status: "resolved"},
		},
		Foreshadowing: []ChapterShadow{
			{Description: "日记本在第24章到宋晚手上，她摸到被划破的纸痕但永远不会知道写的是什么", PlantedChapter: 5, PayoffChapter: 24, Status: "resolved"},
		},
		JayChouSong: "安静", JayChouUsage: "日记本上的歌词——她认出是因为高中广播站同一天放过——'我会学着放弃你 / 是因为我太爱你'",
		BeatType: "release", MonoNoAware: "'你哪怕问过我一次呢'——方向盘前，一个人，雨刮器动了一下",
	},

	{
		Number: 25, Title: "没有味道的空气（尾声）", Volume: "下卷·回响", VolumeNum: 3,
		TimeLabel: "几个月后", POV: "宋晚", ScentLevel: 0.8, WordTarget: 5000,
		EmotionalTarget: "归零。呼出来。没有释怀——就是继续活着。",
		KeyDetails: []string{
			"宝塔路——梧桐树还在——化肥厂的烟囱拆了——天空比二十年前干净了很多",
			"空气里什么味道都没有",
			"她走到初中校门口——放学铃响——孩子们冲出来",
			"两个少年——一男一女——前后脚走着——隔着五米——男生慢半步——女生放慢了脚步",
			"然后他们走远了——他们不是江辞和宋晚——他们是另外的人——世界在往前走了",
			"宋晚站在那里——右手按住了左胸口——那里已经不疼了——但她还是做了这个动作——最后一次",
			"放学的人潮散了——她也转身——往另一个方向走了",
			"那天晚上回到住处——打开灯——鞋一脱倒进沙发",
			"手机屏幕亮了一下——天气预报——明天晴，12到22度",
			"她看了一眼——锁屏",
			"没有消息来——也没有消息去",
			"翻了个身——空气里确实什么味道都没有——连洗衣液的味道都没有",
			"安静得像一段音乐结束以后那几秒钟——什么都没有——也没有下一首",
			"故事结束。药味散了。",
		},
		Constraints: []string{
			"比第22章短——不能有'终于说完了'的感觉",
			"不能有'她微笑了'、'她释怀了'——没有释怀——就是继续活着",
			"'明天晴，12到22度'——天气预报没有意义——但世界就是会继续报天气预报——这是最好的结尾",
		},
		Characters: []ChapterChar{
			{Name: "宋晚", State: "回到宝塔路，看到两个少年像当年的他们，做了最后一次按胸口的动作，回家，看天气预报，翻身——故事结束", POV: true},
		},
		Objects: []ChapterObj{
			{Name: "保温杯", FirstApp: false},
			{Name: "信与药方", FirstApp: false},
		},
		JayChouSong: "稻香", JayChouUsage: "小女孩书包上挂件在放——'回家吧回到最初的美好'——但她回不去了——他也回不去了",
		BeatType: "release", MonoNoAware: "空气里什么味道都没有——安静得像一段音乐结束以后那几秒钟",
		Foreshadowing: []ChapterShadow{
			{Description: "身体记忆——右手按胸口在第25章做最后一次（已经不疼了）", PlantedChapter: 20, PayoffChapter: 25, Status: "resolved"},
		},
	},
}
