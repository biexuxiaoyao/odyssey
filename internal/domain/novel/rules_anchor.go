package noveldomain

// ─────────────────────────────────────────────────────────────
// AnchorRule — 单条时间线/场景锚点规则
//
// 每条规则定义一个时间区块（FromChapter … ToChapter），在该区
// 块内，LLM 生成的正文必须含有至少一个 MustContain 词，且不得
// 包含任何 Forbidden 词。
//
// 扩展方式 —— 追加条目：
//
//	{1,  3, []string{"保温杯", "宝塔路"},   []string{}},                     // 序曲
//	{26, 30, []string{"十年后", "重逢"},    []string{"米兰", "鸽子"}},      // 番外
//
// 为什么这比 per-chapter map 更稳：
//   - 范围匹配消除 "ch03 写了规则但 ch04 忘了写" 的断层风险
//   - 同一语义区块（如同班期 ch01–ch06）只需一条 range 规则
//   - 新增章节只需插入一条 range，无需跳到 map 底部追加 key
//
// ─────────────────────────────────────────────────────────────
type AnchorRule struct {
	FromChapter int
	ToChapter   int
	MustContain []string // 正文必须至少命中一个（≥ 1）
	Forbidden   []string // 正文不得出现任何一个
}

// ── 25 章锚点规则集 ───────────────────────────────────────
// 来源：chapters.yaml TimeLabel + key_details + STRUCTURE.md
// 维护者修改此表即可，无须改动 Validate 逻辑。
var AnchorRules = []AnchorRule{
	// 上卷·苦香（ch01–ch12）
	{1, 1, []string{"初二", "开学", "保温杯", "1999"}, []string{}},
	{2, 2, []string{"宝塔路", "梧桐树", "伞"}, []string{}},
	{3, 3, []string{"砂锅", "四楼", "楼梯"}, []string{}},
	{4, 4, []string{"冬天", "请假", "苦不苦", "并排"}, []string{}},
	{5, 5, []string{"初三", "毕业照", "中考", "倒计时"}, []string{}},
	{6, 6, []string{"毕业", "信", "意大利", "初中"}, []string{"大学", "宿舍", "住了四年", "学士帽", "毕业证书", "大四", "教授", "室友"}},
	{7, 7, []string{"高一", "不同班", "七班", "三楼"}, []string{}},
	{8, 8, []string{"八百米", "跑完", "操场"}, []string{}},
	{9, 9, []string{"退出", "日记", "退缩", "放弃"}, []string{}},
	{10, 10, []string{"苏念北", "打球", "知道"}, []string{}},
	{11, 11, []string{"走廊", "高三", "五十米"}, []string{}},
	{12, 12, []string{"车站", "高考", "柱子", "大巴"}, []string{}},
	// 中卷·散了（ch13–ch21）
	{13, 13, []string{"南京", "大学", "停药", "新生活"}, []string{}},
	{14, 14, []string{"急诊", "冬天", "徐州", "朋友圈"}, []string{}},
	{15, 15, []string{"苏念北", "照片", "徐州"}, []string{}},
	{16, 16, []string{"中药房", "路过", "忘了"}, []string{}},
	{17, 17, []string{"大学", "毕业", "宝塔路", "错过"}, []string{"学士帽"}},
	{18, 18, []string{"结婚", "婚礼", "红包", "雨"}, []string{}},
	{19, 19, []string{"药盒", "没拆", "床头"}, []string{}},
	{20, 20, []string{"离婚", "出租屋", "按胸口", "药味"}, []string{}},
	{21, 21, []string{"最后", "烧", "翻", "伞", "磁带"}, []string{}},
	// 下卷·回响（ch22–ch25）
	{22, 22, []string{"米兰", "鸽子", "中药味", "广场", "喊"}, []string{}},
	{23, 23, []string{"药方", "看懂", "去年秋天", "走了"}, []string{}},
	{24, 24, []string{"苏念北", "信", "知道", "日记"}, []string{}},
	{25, 25, []string{"宝塔路", "没有味道", "梧桐树"}, []string{}},
}

// ─────────────────────────────────────────────────────────────
// RelationRule — 单条关系/身份/动作骨架规则
//
// 每条规则在一个章节范围内禁止若干词汇（MustNot），并可选的
// 要求一个带角色绑定的动作序列（Skeleton）。
//
// 扩展方式：
//
//	Skeleton: []SkeletonStep{
//	  {Actor:"江辞", AnyOf:[]string{"递","伞"}, Note:"递伞"},
//	}
//
// MustNot 中如果命中任何词 → quality.Critical。
// Skeleton 缺步或角色错 → quality.Error / Critical。
// ─────────────────────────────────────────────────────────────
type RelationRule struct {
	FromChapter int
	ToChapter   int
	MustNot     []string       // 禁止词汇
	Skeleton    []SkeletonStep // 动作骨架（可选）
}

// SkeletonStep — 骨架中的一步，绑定执行角色和关键词。
type SkeletonStep struct {
	Actor string   // 应执行该动作的角色（空 = 不限）
	AnyOf []string // 至少一个关键词需在正文中出现
	Note  string   // 人类可读的步骤说明
}

// ── 关系/身份/动作骨架规则集 ─────────────────────────────
// 来源：STRUCTURE.md + CHARACTERS.md + COUNTER_FORCES.md
var RelationRules = []RelationRule{
	// ch01–ch06：同班（初二 3 班），不得出现分班词汇
	{1, 6, []string{"隔壁班", "不同班", "七班"}, nil},
	// ch02 专属：递伞动作骨架（江辞递伞 → 走进雨里 → 书包湿）
	{2, 2, []string{"隔壁班", "不同班", "七班", "不认识他"},
		[]SkeletonStep{
			{Actor: "江辞", AnyOf: []string{"递", "伞", "雨"}, Note: "江辞递伞给宋晚"},
			{Actor: "江辞", AnyOf: []string{"雨里", "走进", "淋"}, Note: "江辞走进雨里，不撑伞"},
			{Actor: "江辞", AnyOf: []string{"书包", "湿"}, Note: "江辞书包湿了，没回头"},
		}},
	// ch06 专属：信背面不可被"看懂"
	{6, 6, []string{"看懂了", "是江辞写给我的", "这是给我的"}, nil},
	// ch08：禁解释型旁白
	{8, 8, []string{"她想找个人说", "她心里想", "她突然明白",
		"她意识到", "她没有理由了", "他没有理由了"}, nil},
	// ch16：全章不出现"江辞"二字（硬约束）
	{16, 16, []string{"江辞"}, nil},
	// ch22：禁心理描写与周杰伦
	{22, 22, []string{"周杰伦", "她哭了", "她终于明白"}, nil},
	// ch25：禁"释怀"类词汇
	{25, 25, []string{"释怀", "放下了", "走出来了", "五年后的"}, nil},
}
