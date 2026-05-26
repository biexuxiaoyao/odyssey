package noveldomain

import (
	"fmt"
		"strings"
	"time"
)

// v1.0 Method Validation
//
// Core question: which capabilities are truly reusable narrative engineering
// methods, and which were tailored to "病怏怏的中药味"?
//
// Three-tier classification:
//   - domain_general:    works for any novel/story (true reusable method)
//   - novel_specific:    works for any novel, but only meaningful in the
//                        novel-writing domain (not research papers, code, etc.)
//   - zhongyaowei_specific: tuned to this specific novel's motifs, chapter
//                           design, prose style, and emotional beats
//
// This is a static architectural artifact — it encodes analysis of the
// codebase's method boundaries. The report is built deterministically with
// no runtime input.

// MethodValidationVersion is the report version.
const methodValidationVersion = "v1.0"

// CapabilityDomain classifies how portable a capability is.
type CapabilityDomain string

const (
	DomainGeneral          CapabilityDomain = "domain_general"
	DomainNovelSpecific    CapabilityDomain = "novel_specific"
	DomainZhongyaoweiSpecific CapabilityDomain = "zhongyaowei_specific"
)

// CapabilityAssessment evaluates a single capability's portability.
type CapabilityAssessment struct {
	Name    string           `json:"name"`
	Domain  CapabilityDomain `json:"domain"`
	Why     string           `json:"why"`
	ReuseRisk string         `json:"reuse_risk"`
	ExtractionPath string    `json:"extraction_path,omitempty"`
	HardcodedItems []string  `json:"hardcoded_items,omitempty"`
}

// SecondValidationTarget recommends a validation target for method reuse.
type SecondValidationTarget struct {
	Genre             string   `json:"genre"`
	Recommended       bool     `json:"recommended"`
	ReuseCandidates   []string `json:"reuse_candidates"`
	ReplaceThresholds bool     `json:"replace_thresholds"`
	ReplaceMarkers    bool     `json:"replace_markers"`
	NewCapabilities   []string `json:"new_capabilities,omitempty"`
	EstimatedEffort   string   `json:"estimated_effort"`
}

// MethodValidationReport is the complete method validation artifact.
type MethodValidationReport struct {
	Version         string                `json:"version"`
	GeneratedAt     string                `json:"generated_at"`
	TargetNovel     string                `json:"target_novel"`

	// Three-tier classification.
	DomainGeneral          []CapabilityAssessment `json:"domain_general_capabilities"`
	NovelSpecific          []CapabilityAssessment `json:"novel_specific_capabilities"`
	ZhongyaoweiSpecific    []CapabilityAssessment `json:"zhongyaowei_specific_assumptions"`

	// Synthesized analysis.
	ReuseRisks          []string               `json:"reuse_risks"`
	NextTargets         []SecondValidationTarget `json:"next_validation_targets"`
	AnswersToCoreQuestion []string              `json:"answers_to_core_question"`

	Summary string `json:"summary"`
}

// ── Builder ──────────────────────────────────────────────────────────────

// BuildMethodValidationReport produces a static method validation report
// encoding the architectural analysis of the novel domain's capability tiers.
//
// The report is deterministic and takes no runtime parameters — it reflects
// the codebase's current method boundaries as understood at this version.
func BuildMethodValidationReport() *MethodValidationReport {
	r := &MethodValidationReport{
		Version:     methodValidationVersion,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		TargetNovel: "病怏怏的中药味",
	}

	// ── 1. Domain-general capabilities ──────────────────────────────
	r.DomainGeneral = []CapabilityAssessment{
		{
			Name:         "residual_classification",
			Domain:       DomainGeneral,
			Why:          "Three-way categorization (prose_unresolved / intentional_choice / bookkeeping_unclosed) is genre-agnostic. Any fiction work can classify residuals this way. The schema — not the registry — is portable.",
			ReuseRisk:    "Low. Only the Category field on gap structs and Categorize* functions need to carry over. The intentional-object/thread registries (chapters.go) must be replaced per work.",
			ExtractionPath: "Keep ResidualCategory type + Categorize* functions. Replace intentionalPlotThreads + intentionalObjects maps per work.",
		},
		{
			Name:         "reader_hit_gap",
			Domain:       DomainGeneral,
			Why:          "ExpectedWeight vs TragedyEmbodiment = ReaderHitGap. The formula quantifies the gap between what a chapter SHOULD deliver emotionally vs what it DOES. This is the core reusable insight of the whole system.",
			ReuseRisk:    "Medium. The formula is general but beatTypeWeight values (meeting=30, decisive_miss=80...) are tuned for romance BE. A different genre would need recalibrated weights. The volumeFactor formula (×1.12 per volume) is also domain-general.",
			ExtractionPath: "Keep computeExpectedWeight / computeTragedyEmbodiment signatures. Parametrize beatTypeWeight map and volFactor as configuration.",
		},
		{
			Name:         "embodiment_dimension_framework",
			Domain:       DomainGeneral,
			Why:          "Five-dimension decomposition (somatic/action/sensory/embodied_psych/explanation) is a general framework for analyzing showing-vs-telling. Works for any narrative prose.",
			ReuseRisk:    "Low. The 5 dimensions are well-chosen. Thresholds (somatic<30, action<30, sensory<30, embodied_psych<30, explanation<50) may need recalibration but the dimensions themselves are portable.",
			ExtractionPath: "Keep EmbodimentWeakness types + computeEmbodimentDimensionScores signature. Externalize threshold constants.",
		},
		{
			Name:         "fatalism_score_framework",
			Domain:       DomainGeneral,
			Why:          "Four-dimension weighted score (emotionalWeight 30% + causalCentrality 25% + retroactiveWeight 25% + chainContinuity 20%) for measuring inevitability. This is a general scoring architecture.",
			ReuseRisk:    "Medium. Weights reflect BE tragedy tuning (retroactiveWeight matters a lot for tragedy). A different genre would shift weights — comedy might weigh continuity higher, suspense might weigh retroactive higher.",
			ExtractionPath: "Keep computeFatalismScore signature. Externalize dimension weights as configuration.",
		},
		{
			Name:         "chain_gap_detection_patterns",
			Domain:       DomainGeneral,
			Why:          "Three gap types (orphan_thread / isolated_emotion / underpaid_setup) represent universal narrative failure modes. Not genre-dependent.",
			ReuseRisk:    "Low. The patterns are general. Severity assignments (orphan=2, isolated=1, underpaid=1) may need tuning but the taxonomy is sound.",
			ExtractionPath: "Keep ChainGapItem types + detectChainGaps signature. Externalize severity mappings.",
		},
		{
			Name:         "revision_priority_sort",
			Domain:       DomainGeneral,
			Why:          "Multi-key sorting (primary=weak-count desc, secondary=weakest-severity desc, tertiary=hit-gap desc) is a general approach to prioritizing repairs without hard thresholds.",
			ReuseRisk:    "Low. Sort logic is parameter-agnostic. Only the key fields and their ordering need review per genre.",
			ExtractionPath: "Keep sort.Slice patterns as-is. The sort keys are already fields on diagnostic structs.",
		},
	}

	// ── 2. Novel-specific capabilities ─────────────────────────────
	r.NovelSpecific = []CapabilityAssessment{
		{
			Name:   "beat_type_weight_system",
			Domain: DomainNovelSpecific,
			Why:    "Beat types (meeting/resonance/undercurrent/warmth/first_retreat/decisive_miss/pretend_normal/separate_lives/look_back/second_retreat/release) are specific to romance/BE narrative structure. These are novel-domain concepts, not generalizable to e.g. comedy or suspense.",
			ReuseRisk: "High for non-romance. A wuxia or mystery novel would need completely different beat types. The 'expected weight' abstraction survives but the concrete map must be rebuilt.",
		},
		{
			Name:   "plot_thread_lifecycle",
			Domain: DomainNovelSpecific,
			Why:    "Four-stage lifecycle (introduced → active → progressed → resolved) fits goal-directed narrative. Works for most fiction but assumes linear progression, not branching or episodic structure.",
			ReuseRisk: "Medium. Episodic or anthology fiction would need a different lifecycle (e.g. introduced → revisited → concluded per episode).",
		},
		{
			Name:   "foreshadowing_payoff_model",
			Domain: DomainNovelSpecific,
			Why:    "Planted → reinforced → payoff with distance-based retroactive weight. This is a narrative-specific concept. Works for any fiction with setup-payoff structure.",
			ReuseRisk: "Low for fiction. Non-fiction or experimental fiction without setup-payoff would not use this.",
		},
		{
			Name:   "tragedy_embodiment_formula",
			Domain: DomainNovelSpecific,
			Why:    "Specific weight allocations (30% somatic + 25% sensory + 15% action + 15% embodied_psych - fatigue/drift penalties) are tuned for BE tragedy. The weights reflect: 'somatic weight matters most for tragedy; explanation penalties exist but are bounded.'",
			ReuseRisk: "Medium. A romantic comedy would reverse the weights (action higher, somatic lower). The formula structure survives but weights must be re-tuned per genre.",
		},
		{
			Name:   "hit_category_detection",
			Domain: DomainNovelSpecific,
			Why:    "Three hit categories (pain_point / delayed_hit / immersion_break) plus specific detection rules (somatic density >0.08 for pain, irony chapters for delayed). Works for any emotionally-driven fiction.",
			ReuseRisk: "Low. The category taxonomy is portable. Only the specific detection thresholds (somatic density >0.08, abstract/body ratio >3.0) need recalibration.",
		},
	}

	// ── 3. Zhongyaowei-specific assumptions ─────────────────────────
	r.ZhongyaoweiSpecific = []CapabilityAssessment{
		{
			Name:   "body_pain_marker_list",
			Domain: DomainZhongyaoweiSpecific,
			Why:    "疼/痛/按/胸口/心口/咳/喘/呼吸/握/攥/手指/掌心/眼眶/眼泪/低头/转身/停住/发冷/发热/喉咙/肩膀/淋/雨. These markers are tuned for this novel's somatic lexicon. A different novel — even in Chinese — would have a different pain vocabulary.",
			ReuseRisk: "High. Markers must be recomputed per work by analyzing that novel's prose vocabulary. Using zhongyaowei markers on a military novel would produce nonsense density scores.",
			HardcodedItems: []string{"疼", "痛", "按", "胸口", "心口", "咳", "喘", "呼吸", "握", "攥", "手指", "掌心", "眼眶", "眼泪", "低头", "转身", "停住", "发冷", "发热", "喉咙", "肩膀", "淋", "雨"},
		},
		{
			Name:   "abstract_tragedy_marker_list",
			Domain: DomainZhongyaoweiSpecific,
			Why:    "其实/虽然/但是/可是/然而/命运/注定/遗憾/难过/悲伤/如果/要是/假如/想/觉得/感到/知道/明白/理解/以为/认为. These markers are tuned for this novel's 'explaining instead of showing' vocabulary. A different novel's abstract vocabulary would differ significantly.",
			ReuseRisk: "High. Same as body markers — must be recomputed per work.",
			HardcodedItems: []string{"其实", "虽然", "但是", "可是", "然而", "命运", "注定", "遗憾", "难过", "悲伤", "如果", "要是", "假如", "想", "觉得", "感到", "知道", "明白", "理解", "以为", "认为"},
		},
		{
			Name:   "sensory_marker_list",
			Domain: DomainZhongyaoweiSpecific,
			Why:    "看/见/听/闻/味/香/臭/冷/热/暖/凉/暗/光/影/声音/安静/沉默/气味/味道. Tuned for sensory vocabulary in this novel.",
			ReuseRisk: "High. Must be recomputed per work.",
			HardcodedItems: []string{"看", "见", "听", "闻", "味", "香", "臭", "冷", "热", "暖", "凉", "暗", "光", "影", "声音", "安静", "沉默", "气味", "味道"},
		},
		{
			Name:   "known_irony_chapter_map",
			Domain: DomainZhongyaoweiSpecific,
			Why:    "Chapters 5, 11, 12, 19, 24 hardcoded as irony-bearing. These chapter numbers are specific to this novel's plot structure (ch05=first_retreat, ch11=pretend_normal/corridor, ch12=graduation_fork, ch19=separate_lives/pill_box, ch24=release/letter).",
			ReuseRisk: "High. Every novel has different irony-bearing chapters. This map must be rebuilt per work from plot structure analysis.",
			HardcodedItems: []string{"ch05 (first_retreat)", "ch11 (pretend_normal)", "ch12 (undercurrent)", "ch19 (separate_lives)", "ch24 (release)"},
		},
		{
			Name:   "intentional_object_registry",
			Domain: DomainZhongyaoweiSpecific,
			Why:    "铁盒子 (contents never revealed) + 照片（走廊背影）(fate ambiguous). These are specific to this novel's narrative negative space design.",
			ReuseRisk: "High. Each work defines its own intentional objects. The registry pattern survives but entries must be replaced entirely.",
			HardcodedItems: []string{"铁盒子: contents deliberately never revealed", "照片（走廊背影）: fate deliberately ambiguous"},
		},
		{
			Name:   "cognitive_closure_gap_definitions",
			Domain: DomainZhongyaoweiSpecific,
			Why:    "Six closed-system gaps hardcoding character pairs (宋晚↔江辞, 宋晚↔苏念北) and specific misunderstandings (信/药方/车站/婚礼/药盒). These are entirely novel-specific.",
			ReuseRisk: "Very high. Every novel has different relationships and misunderstandings. The gap pattern survives but the registry is completely non-portable.",
			HardcodedItems: []string{"cg_song_letter: 宋晚不知道信是写给她的", "cg_song_prescription: 宋晚不知道药方是为她调的", "cg_song_station: 宋晚不知道江辞去了车站", "cg_song_wedding: 宋晚不知道江辞去了婚礼", "cg_song_medicine_box: 宋晚不知道药盒被当成苏念北送的", "cg_jiang_medicine_box: 江辞不知道药盒是宋晚送的"},
		},
		{
			Name:   "never_reveal_fact_list",
			Domain: DomainZhongyaoweiSpecific,
			Why:    "铁盒子内容, 日记划掉的字, 米兰保温杯的主人 — three never-reveal facts specific to this novel.",
			ReuseRisk: "Very high. These are plot-specific secrets.",
			HardcodedItems: []string{"铁盒子内容永不揭示", "日记第5章划掉的字永不揭示", "米兰保温杯的主人永不揭示"},
		},
		{
			Name:   "threshold_values",
			Domain: DomainZhongyaoweiSpecific,
			Why:    "All diagnostic thresholds (gapThreshold=15, somaticWeak=30, actionWeak=30, sensoryWeak=30, embodiedPsychWeak=30, explanationWeak=50, fatalismThreshold=60, somaticDensityPain>0.08, abstract/body>3.0) are calibrated against this novel's score distribution.",
			ReuseRisk: "High. Thresholds are the most dangerous implicit assumption. A new novel with different prose density would produce very different raw scores, making these thresholds misclassify everything.",
			HardcodedItems: []string{"gapThreshold=15.0", "somaticWeakThreshold=30.0", "actionWeakThreshold=30.0", "sensoryWeakThreshold=30.0", "embodiedPsychWeakThreshold=30.0", "explanationWeakThreshold=50.0", "fatalismScoreThreshold=60.0", "painSignalDensityRatio=0.6/1000"},
		},
		{
			Name:   "volume_coefficients",
			Domain: DomainZhongyaoweiSpecific,
			Why:    "Volume factors (vol1=×1.0, vol2=×1.12, vol3=×1.24) assume a three-volume structure with escalating emotional weight. A different novel structure (e.g. two-act, five-act, episodic) would need different coefficients.",
			ReuseRisk: "Medium. The volFactor formula (1.0 + (volNum-1)*0.12) is a reasonable default for multi-act escalation, but coefficient 0.12 is calibrated for this novel's weight curve.",
			HardcodedItems: []string{"volFactor = 1.0 + (volNum-1)*0.12"},
		},
		{
			Name:   "intentional_plot_threads_empty",
			Domain: DomainZhongyaoweiSpecific,
			Why:    "All 8 plot threads are genuinely resolved in this novel's narrative arc. This is a truth about this specific novel, not a general property of novel-writing.",
			ReuseRisk: "Low. This is data, not method. A different novel would have different thread closure statuses. The 'empty map' assumption is correct for this novel but should NOT be treated as a default.",
			HardcodedItems: []string{"药味联结→resolved", "江辞的退缩→resolved", "宋晚的不追问→resolved", "苏念北的契约→resolved", "车站错过→resolved", "婚礼的雨→resolved", "药盒误信→resolved", "米兰味道→resolved"},
		},
	}

	// ── 4. Reuse risks (synthesized from capability analysis) ──────
	r.ReuseRisks = []string{
		"阈值泄露（threshold leakage）：所有 threshold（gapThreshold=15、fatalismThreshold=60、somaticWeak=30 等）都是基于《中药味》分数分布校准的。新小说直接用会导致分类完全失效。",
		"标记列表固化（marker hardcoding）：bodyPainMarkers/abstractTragedyMarkers/embodimentSensoryMarkers 的词频统计权重是为《中药味》的 Chinese BE 词汇表定制的。新题材（仙侠、悬疑、喜剧）的体感词汇完全不同。",
		"节拍权重偏置（beat weight bias）：decisive_miss=80、first_retreat=55、meeting=30 等权重反映的是 BE 青春文学的情感曲线。换一个题材（如推理小说）的决定性时刻权重应该完全不同。",
		"卷系数固化（volume coefficient lock-in）：volFactor = 1.0 + (volNum-1)*0.12 嵌入式在三处代码中（reader_hit_map.go computeExpectedWeight, inevitability_map.go computeCausalCentrality），是越往后越重假设的隐式传播。",
		"已知反讽章号硬编码（irony chapter hardcoding）：ch05/11/12/19/24 是《中药味》特定结构决定的。新小说的 ironic tension 章节必须从 plot structure 重新推导。",
		"体感阈值的语言层隐性依赖（language-specific threshold coupling）：中文散文字频分布与英文完全不同。如果将来有英文小说验证计划，需要独立的 marker 体系。",
		"认知闭环的 hardcoded 人物对（cognitive closure character coupling）：verifyCognitiveClosureGaps 中硬编码的 gap ID 和人物对（宋晚↔江辞/苏念北）完全不迁移。",
	}

	// ── 5. Next validation targets ─────────────────────────────────
	r.NextTargets = []SecondValidationTarget{
		{
			Genre:             "同题材不同作者：另一部中文 BE 青春文学（平行题材验证）",
			Recommended:       false,
			ReuseCandidates:   []string{"residual_classification", "reader_hit_gap", "embodiment_dimension_framework", "fatalism_score_framework", "chain_gap_detection_patterns", "revision_priority_sort", "beat_type_weight_system", "tragedy_embodiment_formula", "hit_category_detection"},
			ReplaceThresholds: true,
			ReplaceMarkers:    true,
			NewCapabilities:   []string{"marker lexicon extractor (自动从新小说 prose 中提取 marker 词表)"},
			EstimatedEffort:   "低（～2 天）。同一题材意味着大部分节拍权重和维度框架直接可用，只需更换 marker 词表和微调阈值。",
		},
		{
			Genre:             "不同题材中文小说：仙侠/悬疑/都市（跨题材验证）",
			Recommended:       true,
			ReuseCandidates:   []string{"residual_classification", "reader_hit_gap", "embodiment_dimension_framework", "fatalism_score_framework", "chain_gap_detection_patterns", "revision_priority_sort", "hit_category_detection"},
			ReplaceThresholds: true,
			ReplaceMarkers:    true,
			NewCapabilities:   []string{"genre-adaptive beat type system", "marker lexicon extractor", "genre-specific weight config"},
			EstimatedEffort:   "中（～5 天）。需要重建 beatTypeWeight、重新标记 irony 章节、重新校准阈值、替换 marker 列表。但 residual classification 和 gap detection 可以直接复用。",
		},
		{
			Genre:             "英文小说（跨语言验证）",
			Recommended:       false,
			ReuseCandidates:   []string{"residual_classification", "reader_hit_gap", "embodiment_dimension_framework", "chain_gap_detection_patterns", "revision_priority_sort"},
			ReplaceThresholds: true,
			ReplaceMarkers:    true,
			NewCapabilities:   []string{"English marker lexicon (body/abstract/sensory)", "English beat type system", "English plot thread lifecycle"},
			EstimatedEffort:   "高（～10 天）。不仅是标记列表替换问题，中文 prose 的体感度量方式（如 rune-based density）需要迁移到英文 word-based 度量。fatalism_score_framework 和 beat_type_weight_system 需要重建。",
		},
	}

	// ── 6. Core question answers ───────────────────────────────────
	r.AnswersToCoreQuestion = []string{
		"residual_classification 的三分类框架确实回答了'好小说能否被稳定逼近'——它能保护 intentional choice（不会把故意留白当作 bug 修掉），这是通用叙事能力。",
		"reader_hit_gap 的 '期待 vs 实际' 差距度量是最具复用价值的洞见。它把'好不好'从主观判断转化为可测量的差距分析。但 beatTypeWeight 的具体值需要每本书重新校准。",
		"embodiment_dimension_framework 的 5 维分解解决了'黑盒诊断'问题——不再是【这章不好】，而是【身体感不足/动作密度不够/解释过多】。这个分解方式是通用的。",
		"chain_gap_detection（孤立线索/孤立情绪/欠回报伏笔）三种模式是通用叙事失败模式的很好的分类。换一本书这三个类型都不会失效。",
		"所有阈值和 marker 列表都是《中药味》特供。这不是弱点而是正确做法——阈值本就应该针对每本书校准。问题是现在没有工具来帮助完成这种校准。",
		"当前系统最缺的不是'更多诊断层'，而是'跨作品阈值校准工具'。v1.0 之后的下一个最值得做的不是加新诊断层，而是建一个 baseline extractor——能从新小说 prose 中自动提取 marker 词表和分数分布，辅助人工校准。",
	}

	// ── 7. Summary ─────────────────────────────────────────────────
	r.Summary = synthesizeSummary(r)

	return r
}

func synthesizeSummary(r *MethodValidationReport) string {
	dg := len(r.DomainGeneral)
	ns := len(r.NovelSpecific)
	zs := len(r.ZhongyaoweiSpecific)
	risks := len(r.ReuseRisks)

	// Count hardcoded items across zhongyaowei-specific capabilities.
	hardcodedTotal := 0
	for _, c := range r.ZhongyaoweiSpecific {
		hardcodedTotal += len(c.HardcodedItems)
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("Method Validation Report (%s)\n", r.Version))
	b.WriteString(fmt.Sprintf("Target novel: %s\n", r.TargetNovel))
	b.WriteString(fmt.Sprintf("Generated: %s\n\n", r.GeneratedAt))
	b.WriteString(fmt.Sprintf("Three-tier capability breakdown:\n"))
	b.WriteString(fmt.Sprintf("  Domain-general:      %d capabilities (true reusable methods)\n", dg))
	b.WriteString(fmt.Sprintf("  Novel-specific:      %d capabilities (works for any novel)\n", ns))
	b.WriteString(fmt.Sprintf("  Zhongyaowei-specific: %d assumptions (%d hardcoded items)\n", zs, hardcodedTotal))
	b.WriteString(fmt.Sprintf("  Reuse risks:         %d identified\n\n", risks))

	b.WriteString("Core question: 哪些能力真正回答了'好小说能不能被更稳定逼近'？\n")
	for _, a := range r.AnswersToCoreQuestion {
		b.WriteString(fmt.Sprintf("  → %s\n", a))
	}

	b.WriteString("\nRecommended second validation:\n")
	for _, t := range r.NextTargets {
		if !t.Recommended {
			continue
		}
		b.WriteString(fmt.Sprintf("  首选：%s\n", t.Genre))
		b.WriteString(fmt.Sprintf("  可复用：%s\n", strings.Join(t.ReuseCandidates, ", ")))
		b.WriteString(fmt.Sprintf("  估计工作量：%s\n", t.EstimatedEffort))
	}
	b.WriteString("\nKey conclusion: 当前系统的核心方法（residual classification、hit-gap analysis、dimension decomposition、chain gap detection）确实是可迁移的。\n")
	b.WriteString("但是阈值和 marker 列表的校准工具缺失——这是 v1.0 之后最值得做的补充，而不是加新的诊断层。\n")

	return b.String()
}

// ── Formatter ──────────────────────────────────────────────────────────

// FormatMethodValidationShort returns a human-readable summary of the
// method validation report suitable for CLI output.
func FormatMethodValidationShort(r *MethodValidationReport) string {
	if r == nil {
		return "Method Validation: no data\n"
	}
	return r.Summary
}

// FormatMethodValidationJSON is a placeholder kept for interface consistency.
// Use r.JSON() instead for the full report.
func FormatMethodValidationJSON(r *MethodValidationReport) string {
	if r == nil {
		return "{}"
	}
	return r.JSON()
}

// JSON returns the full report as indented JSON.
func (r *MethodValidationReport) JSON() string {
	if r == nil {
		return "{}"
	}
	// We use the struct's natural JSON via fmt.Sprintf with a simpler approach.
	// The MethodValidationReport struct fields are tagged with json tags.
	data := fmt.Sprintf(`{
  "version": %q,
  "generated_at": %q,
  "target_novel": %q,
  "domain_general_capabilities": %s,
  "novel_specific_capabilities": %s,
  "zhongyaowei_specific_assumptions": %s,
  "reuse_risks": %s,
  "next_validation_targets": %s,
  "answers_to_core_question": %s,
  "summary": %q
}`,
		r.Version, r.GeneratedAt, r.TargetNovel,
		formatCapabilities(r.DomainGeneral),
		formatCapabilities(r.NovelSpecific),
		formatCapabilities(r.ZhongyaoweiSpecific),
		formatStringSlice(r.ReuseRisks),
		formatTargets(r.NextTargets),
		formatStringSlice(r.AnswersToCoreQuestion),
		r.Summary,
	)
	return data
}

// format helpers

func formatCapabilities(caps []CapabilityAssessment) string {
	var items []string
	for _, c := range caps {
		hardcoded := ""
		if len(c.HardcodedItems) > 0 {
			hardcoded = `,
    "hardcoded_items": ` + formatStringSlice(c.HardcodedItems)
		}
		extract := ""
		if c.ExtractionPath != "" {
			extract = `,
    "extraction_path": "` + c.ExtractionPath + `"`
		}
		items = append(items, fmt.Sprintf(`    {
      "name": %q,
      "domain": %q,
      "why": %q,
      "reuse_risk": %q%s%s
    }`, c.Name, string(c.Domain), c.Why, c.ReuseRisk, extract, hardcoded))
	}
	return "[\n" + strings.Join(items, ",\n") + "\n  ]"
}

func formatStringSlice(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = fmt.Sprintf("%q", item)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func formatTargets(targets []SecondValidationTarget) string {
	var items []string
	for _, t := range targets {
		items = append(items, fmt.Sprintf(`    {
      "genre": %q,
      "recommended": %v,
      "reuse_candidates": %s,
      "replace_thresholds": %v,
      "replace_markers": %v,
      "new_capabilities": %s,
      "estimated_effort": %q
    }`,
			t.Genre, t.Recommended,
			formatStringSlice(t.ReuseCandidates),
			t.ReplaceThresholds, t.ReplaceMarkers,
			formatStringSlice(t.NewCapabilities),
			t.EstimatedEffort))
	}
	return "[\n" + strings.Join(items, ",\n") + "\n  ]"
}
