package noveldomain

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// v0.9 Inevitability Map (不可避免性定稿)
//
// Moves from per-chapter diagnostics (v0.7 hit-gap, v0.8 embodiment) to
// book-level chain analysis. Core question: which chapters are already
// building "it could only end this way", and which are still isolated
// sad events?
//
// Three chain types:
//   - causal (因果链): plot thread progression — thread A's resolution
//     enables thread B's activation
//   - emotional (情绪链): emotional weight accumulation — chapter N's
//     payload is necessary for chapter N+M's payoff
//   - misread (误读链): retroactive reframing — later information
//     changes the reader's understanding of earlier chapters
//
// Key metric: FatalismScore per chapter (0-100)
//   - emotionalWeight (30%): beat type weight × volume + resolved threads
//   - causalCentrality (25%): plot thread density in this chapter
//   - retroactiveWeight (25%): foreshadowing-to-payoff distance + irony
//   - chainContinuity (20%): smoothness of thread transitions

const inevitabilityMapVersion = "v0.9"

// InevitabilityChainType identifies which type of inevitability chain.
type InevitabilityChainType string

const (
	ChainCausal    InevitabilityChainType = "causal"
	ChainEmotional InevitabilityChainType = "emotional"
	ChainMisread   InevitabilityChainType = "misread"
)

// ChainLink represents a single link in an inevitability chain.
type ChainLink struct {
	FromChapter int     `json:"from_chapter"`
	ToChapter   int     `json:"to_chapter"`
	ChainType   string  `json:"chain_type"`
	Strength    float64 `json:"strength"`
	Description string  `json:"description"`
}

// ChapterInevitability captures per-chapter contribution to inevitability.
type ChapterInevitability struct {
	Chapter           int     `json:"chapter"`
	Title             string  `json:"title"`
	FatalismScore     float64 `json:"fatalism_score"`
	EmotionalWeight   float64 `json:"emotional_weight"`
	CausalCentrality  float64 `json:"causal_centrality"`
	RetroactiveWeight float64 `json:"retroactive_weight"`
	ChainContinuity   float64 `json:"chain_continuity"`
	WeakestChain      string  `json:"weakest_chain"`
	GapAnalysis       string  `json:"gap_analysis,omitempty"`
}

// ChainGapItem identifies a specific broken link in an inevitability chain.
type ChainGapItem struct {
	Chapter     int    `json:"chapter"`
	GapType     string `json:"gap_type"`
	Severity    int    `json:"severity"`
	Description string `json:"description"`
}

// InevitabilityMapReport is the book-level inevitability view.
type InevitabilityMapReport struct {
	Version         string                 `json:"version"`
	Chains          map[string][]ChainLink `json:"chains"`
	Contributions   []ChapterInevitability `json:"contributions"`
	ChainGaps       []ChainGapItem         `json:"chain_gaps"`
	PriorityFinalize []ChapterInevitability `json:"priority_finalize"`
	Summary         string                 `json:"summary"`
}

// ── Known irony chapters (from reader_hit_map.go detectHitCategories) ──

var knownIronyChapters = map[int]bool{
	5:  true,  // first_retreat — reader knows more about the relationship
	11: true,  // pretend_normal — corridor scene, reader knows farewell is near
	12: true,  // undercurrent — graduation fork, reader knows both still care
	19: true,  // separate_lives — 药盒, reader has both POVs
	24: true,  // release — 苏念北的信, full knowledge reframes earlier chapters
}

// ── Chain continuity helpers ─────────────────────────────────────────

// threadStatusWeight assigns weight to a thread's progression stage.
// Later stages = higher weight = more contribution to inevitability.
func threadStatusWeight(status string) float64 {
	switch status {
	case "resolved":
		return 4
	case "progressed":
		return 3
	case "active":
		return 2
	case "introduced":
		return 1
	default:
		return 0
	}
}

// threadContinuesFrom checks whether a chapter's thread set continues
// a thread from the previous chapter.
func threadContinuesFrom(current ChapterDef, prev ChapterDef) bool {
	prevTitles := make(map[string]bool, len(prev.PlotThreads))
	for _, pt := range prev.PlotThreads {
		prevTitles[pt.Title] = true
	}
	for _, pt := range current.PlotThreads {
		if prevTitles[pt.Title] {
			return true
		}
	}
	return false
}

// threadIntroducedHere returns true if this thread appears in this chapter
// but did not appear in the previous chapter.
func threadIntroducedHere(current ChapterDef, prev ChapterDef) bool {
	if len(prev.PlotThreads) == 0 {
		return false // first chapter, no "introduced" semantics
	}
	prevTitles := make(map[string]bool, len(prev.PlotThreads))
	for _, pt := range prev.PlotThreads {
		prevTitles[pt.Title] = true
	}
	for _, pt := range current.PlotThreads {
		if !prevTitles[pt.Title] {
			return true
		}
	}
	return false
}

// threadDisappearsAfter returns true if a thread in this chapter does not
// appear in the next chapter.
func threadDisappearsAfter(current ChapterDef, next ChapterDef) bool {
	if next.Number == 0 {
		return false // last chapter
	}
	nextTitles := make(map[string]bool, len(next.PlotThreads))
	for _, pt := range next.PlotThreads {
		nextTitles[pt.Title] = true
	}
	for _, pt := range current.PlotThreads {
		if !nextTitles[pt.Title] {
			return true
		}
	}
	return false
}

// ── Dimension computation ───────────────────────────────────────────

// computeEmotionalWeight returns expectedWeight from reader_hit_map.go.
// Reuses computeExpectedWeight.
func computeEmotionalWeight(ch ChapterDef) float64 {
	return computeExpectedWeight(ch)
}

// computeCausalCentrality measures how central this chapter is to plot
// thread progression. More threads = more central. Resolved/introduced
// threads get extra weight.
func computeCausalCentrality(ch ChapterDef) float64 {
	if len(ch.PlotThreads) == 0 {
		return 0
	}
	score := 0.0
	for _, pt := range ch.PlotThreads {
		switch pt.Status {
		case "resolved":
			score += 3
		case "introduced":
			score += 2.5
		case "progressed":
			score += 2
		case "active":
			score += 1.5
		default:
			score += 1
		}
	}
	// Volume factor: later volumes carry more causal weight.
	volFactor := 1.0 + float64(ch.VolumeNum-1)*0.15
	score *= volFactor
	if score > 100 {
		score = 100
	}
	return score
}

// computeRetroactiveWeight measures how much this chapter gains emotional
// weight when the reader looks back after later revelations.
func computeRetroactiveWeight(ch ChapterDef) float64 {
	score := 0.0
	// Foreshadowing: each planted/reinforced shadow adds weight based on
	// how far ahead its payoff is (far = more retroactive potential).
	for _, fs := range ch.Foreshadowing {
		if fs.Status == "planted" || fs.Status == "reinforced" {
			payoffDist := 0
			if fs.PayoffChapter > 0 {
				payoffDist = fs.PayoffChapter - ch.Number
			} else {
				payoffDist = 10 // default: assume long-range
			}
			if payoffDist > 3 {
				score += 15
			} else if payoffDist > 0 {
				score += 10
			}
		}
	}
	// Irony chapters: reader knows more than characters, creating
	// retroactive pain when re-reading.
	if knownIronyChapters[ch.Number] {
		score += 25
	}
	if score > 100 {
		score = 100
	}
	return score
}

// computeChainContinuity measures how smoothly plot threads transition
// through this chapter compared to previous/next chapters.
func computeChainContinuity(ch ChapterDef, defsByNum map[int]ChapterDef) float64 {
	score := 50.0 // base
	prev, hasPrev := defsByNum[ch.Number-1]
	next, hasNext := defsByNum[ch.Number+1]

	if hasPrev && threadContinuesFrom(ch, prev) {
		score += 10
	}
	if hasPrev && !threadIntroducedHere(ch, prev) && len(ch.PlotThreads) > 0 {
		score += 5 // smooth continuation
	}
	if hasPrev && threadIntroducedHere(ch, prev) {
		score -= 20 // new thread with no setup
	}
	if hasNext && threadDisappearsAfter(ch, next) {
		score -= 15 // thread drops without resolution
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return score
}

// computeFatalismScore combines all four dimensions.
func computeFatalismScore(emotional, causal, retroactive, continuity float64) float64 {
	return emotional*0.30 + causal*0.25 + retroactive*0.25 + continuity*0.20
}

// identifyWeakestChain returns which dimension contributed least to the
// fatalism score (relative to max possible for that dimension).
func identifyWeakestChain(emotional, causal, retroactive, continuity float64) string {
	// Normalize each to its max possible (100) and find the weakest.
	maxContrib := 100.0
	contributions := map[string]float64{
		"emotional":   emotional / maxContrib * 0.30,
		"causal":      causal / maxContrib * 0.25,
		"retroactive": retroactive / maxContrib * 0.25,
		"continuity":  continuity / maxContrib * 0.20,
	}
	minContrib := 1.0
	weakest := "emotional"
	for name, contrib := range contributions {
		if contrib < minContrib {
			minContrib = contrib
			weakest = name
		}
	}
	names := map[string]string{
		"emotional":   "情绪链",
		"causal":      "因果链",
		"retroactive": "误读链",
		"continuity":  "连续性",
	}
	if label, ok := names[weakest]; ok {
		return label
	}
	return "情绪链"
}

// ── Gap detection ────────────────────────────────────────────────────

func detectChainGaps(defs []ChapterDef, defsByNum map[int]ChapterDef) []ChainGapItem {
	var gaps []ChainGapItem

	// Thread introduced but never appears again.
	allThreadStatus := make(map[string]string)
	for _, ch := range defs {
		for _, pt := range ch.PlotThreads {
			allThreadStatus[pt.Title] = pt.Status
		}
	}
	// Track which threads only appear once.
	threadAppearances := make(map[string]int)
	for _, ch := range defs {
		seen := make(map[string]bool)
		for _, pt := range ch.PlotThreads {
			if !seen[pt.Title] {
				threadAppearances[pt.Title]++
				seen[pt.Title] = true
			}
		}
	}
	for _, ch := range defs {
		for _, pt := range ch.PlotThreads {
			if pt.Status == "introduced" && threadAppearances[pt.Title] <= 1 {
				gaps = append(gaps, ChainGapItem{
					Chapter:     ch.Number,
					GapType:     "orphan_thread",
					Severity:    2,
					Description: fmt.Sprintf("线索「%s」在本章引入后再无后续——孤立的因果起点", pt.Title),
				})
			}
		}
		// High expected weight but low causal centrality = isolated emotional event.
		expectedW := computeExpectedWeight(ch)
		if expectedW >= 55 {
			causal := computeCausalCentrality(ch)
			if causal < 20 {
				gaps = append(gaps, ChainGapItem{
					Chapter:     ch.Number,
					GapType:     "isolated_emotion",
					Severity:    1,
					Description: fmt.Sprintf("情绪权重高(%.0f)但因果中心度低(%.0f)——情节未接入命运链", expectedW, causal),
				})
			}
		}
		// Foreshadowing without payoff after 5+ chapters.
		for _, fs := range ch.Foreshadowing {
			payoffCh := fs.PayoffChapter
			if payoffCh == 0 {
				continue
			}
			if payoffCh-ch.Number > 5 {
				gaps = append(gaps, ChainGapItem{
					Chapter:     ch.Number,
					GapType:     "underpaid_setup",
					Severity:    1,
					Description: fmt.Sprintf("伏笔「%s」设于ch%02d但回报在ch%02d——中间间隔过长，需加强伏流", truncateStr(fs.Description, 30), ch.Number, payoffCh),
				})
			}
		}
	}

	// Sort by severity desc, then chapter asc.
	sort.Slice(gaps, func(i, j int) bool {
		if gaps[i].Severity != gaps[j].Severity {
			return gaps[i].Severity > gaps[j].Severity
		}
		return gaps[i].Chapter < gaps[j].Chapter
	})
	return gaps
}

func truncateStr(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "..."
}

// ── Summary generation ───────────────────────────────────────────────

func generateInevitabilitySummary(contribs []ChapterInevitability, gaps []ChainGapItem) string {
	if len(contribs) == 0 {
		return "无数据"
	}
	// Count chapters below various fatalism thresholds.
	weakCount := 0
	total := len(contribs)
	sum := 0.0
	minScore := 100.0
	minCh := 0
	for _, c := range contribs {
		sum += c.FatalismScore
		if c.FatalismScore < 50 {
			weakCount++
		}
		if c.FatalismScore < minScore {
			minScore = c.FatalismScore
			minCh = c.Chapter
		}
	}
	avg := sum / float64(total)

	parts := []string{
		fmt.Sprintf("不可避免性评分：平均%.0f/100", avg),
	}
	if weakCount > 0 {
		parts = append(parts, fmt.Sprintf("低于50分%d章", weakCount))
	}
	parts = append(parts, fmt.Sprintf("最弱章ch%02d(%.0f)", minCh, minScore))
	if len(gaps) > 0 {
		parts = append(parts, fmt.Sprintf("链断点%d处", len(gaps)))
	}
	return strings.Join(parts, "，")
}

// ── Builder ──────────────────────────────────────────────────────────

// BuildInevitabilityMap is the main entry point. It produces a book-level
// inevitability view from chapter definitions and existing diagnostics.
func BuildInevitabilityMap(defs []ChapterDef, readerHitMap *ReaderHitMap) *InevitabilityMapReport {
	if len(defs) == 0 {
		return nil
	}

	r := &InevitabilityMapReport{
		Version:       inevitabilityMapVersion,
		Chains:        make(map[string][]ChainLink),
		Contributions: make([]ChapterInevitability, 0, len(defs)),
	}

	// Build def-by-number lookup for cross-chapter analysis.
	defsByNum := make(map[int]ChapterDef, len(defs))
	for _, ch := range defs {
		defsByNum[ch.Number] = ch
	}

	// Build hit-gap lookup from ReaderHitMap.
	hitGapLookup := make(map[int]float64)
	if readerHitMap != nil {
		for _, p := range readerHitMap.Chapters {
			hitGapLookup[p.Chapter] = p.ReaderHitGap
		}
	}

	// Step 1: Compute per-chapter inevitability.
	for _, ch := range defs {
		emotionalW := computeEmotionalWeight(ch)
		causal := computeCausalCentrality(ch)
		retroactive := computeRetroactiveWeight(ch)
		continuity := computeChainContinuity(ch, defsByNum)
		fatalism := computeFatalismScore(emotionalW, causal, retroactive, continuity)
		weakest := identifyWeakestChain(emotionalW, causal, retroactive, continuity)
		gapAnalysis := generateInevitabilityGapText(ch, emotionalW, causal, retroactive, continuity)

		contrib := ChapterInevitability{
			Chapter:           ch.Number,
			Title:             ch.Title,
			FatalismScore:     round6(fatalism),
			EmotionalWeight:   round6(emotionalW),
			CausalCentrality:  round6(causal),
			RetroactiveWeight: round6(retroactive),
			ChainContinuity:   round6(continuity),
			WeakestChain:      weakest,
			GapAnalysis:       gapAnalysis,
		}
		r.Contributions = append(r.Contributions, contrib)
	}

	// Step 2: Build chain links.
	allChains := buildChainLinks(defs, defsByNum)
	for chainType, links := range allChains {
		r.Chains[string(chainType)] = links
	}

	// Step 3: Detect chain gaps.
	r.ChainGaps = detectChainGaps(defs, defsByNum)

	// Step 4: Build priority finalize list — chapters with FatalismScore < 60,
	// sorted by FatalismScore ascending (worst first), then hit-gap descending.
	var priority []ChapterInevitability
	for _, c := range r.Contributions {
		if c.FatalismScore < 60 {
			priority = append(priority, c)
		}
	}
	sort.Slice(priority, func(i, j int) bool {
		if priority[i].FatalismScore != priority[j].FatalismScore {
			return priority[i].FatalismScore < priority[j].FatalismScore // lower = worse
		}
		// Tie-break: higher hit-gap = worse.
		gapI := hitGapLookup[priority[i].Chapter]
		gapJ := hitGapLookup[priority[j].Chapter]
		if gapI != gapJ {
			return gapI > gapJ
		}
		return priority[i].Chapter < priority[j].Chapter
	})
	r.PriorityFinalize = priority

	// Step 5: Generate summary.
	r.Summary = generateInevitabilitySummary(r.Contributions, r.ChainGaps)

	return r
}

// buildChainLinks constructs all three chain types from chapter definitions.
func buildChainLinks(defs []ChapterDef, defsByNum map[int]ChapterDef) map[InevitabilityChainType][]ChainLink {
	chains := map[InevitabilityChainType][]ChainLink{
		ChainCausal:    nil,
		ChainEmotional: nil,
		ChainMisread:   nil,
	}

	// Causal chain: plot thread continuity between adjacent chapters.
	for i, ch := range defs {
		if i == 0 {
			continue
		}
		prev := defs[i-1]
		if threadContinuesFrom(ch, prev) {
			chains[ChainCausal] = append(chains[ChainCausal], ChainLink{
				FromChapter: prev.Number,
				ToChapter:   ch.Number,
				ChainType:   string(ChainCausal),
				Strength:    70,
				Description: fmt.Sprintf("线索延续——ch%02d→ch%02d有共同情节线", prev.Number, ch.Number),
			})
		}
	}

	// Emotional chain: beat type progression.
	// Key emotional beats create chain links when a high-weight chapter
	// is preceded by another high-weight chapter within 3 chapters.
	type beatInfo struct {
		num     int
		weight  float64
		beat    string
	}
	beats := make([]beatInfo, 0, len(defs))
	for _, ch := range defs {
		w := computeExpectedWeight(ch)
		if w >= 55 {
			beats = append(beats, beatInfo{ch.Number, w, ch.BeatType})
		}
	}
	for i, b := range beats {
		if i == 0 {
			continue
		}
		prev := beats[i-1]
		if b.num-prev.num <= 3 {
			chains[ChainEmotional] = append(chains[ChainEmotional], ChainLink{
				FromChapter: prev.num,
				ToChapter:   b.num,
				ChainType:   string(ChainEmotional),
				Strength:    (prev.weight + b.weight) / 2,
				Description: fmt.Sprintf("情绪累积——ch%02d(%s,%.0f)→ch%02d(%s,%.0f)，间隔%d章",
					prev.num, prev.beat, prev.weight, b.num, b.beat, b.weight, b.num-prev.num),
			})
		}
	}

	// Misread chain: foreshadowing-to-payoff + irony continuity.
	// Find foreshadowing that pays off in later chapters.
	for _, ch := range defs {
		for _, fs := range ch.Foreshadowing {
			if fs.PayoffChapter > 0 && fs.PayoffChapter > ch.Number {
				strength := 50.0
				payoffDist := fs.PayoffChapter - ch.Number
				if payoffDist > 5 {
					strength = 80 // long-range = stronger retroactive effect
				} else if payoffDist > 2 {
					strength = 65
				}
				chains[ChainMisread] = append(chains[ChainMisread], ChainLink{
					FromChapter: ch.Number,
					ToChapter:   fs.PayoffChapter,
					ChainType:   string(ChainMisread),
					Strength:    strength,
					Description: fmt.Sprintf("伏笔回报——ch%02d设「%s」，ch%02d揭示",
						ch.Number, truncateStr(fs.Description, 25), fs.PayoffChapter),
				})
			}
		}
	}

	// Add irony-based misread chains: consecutive irony chapters.
	var ironyOrder []int
	for _, ch := range defs {
		if knownIronyChapters[ch.Number] {
			ironyOrder = append(ironyOrder, ch.Number)
		}
	}
	for i, chNum := range ironyOrder {
		if i == 0 {
			continue
		}
		prevNum := ironyOrder[i-1]
		chains[ChainMisread] = append(chains[ChainMisread], ChainLink{
			FromChapter: prevNum,
			ToChapter:   chNum,
			ChainType:   string(ChainMisread),
			Strength:    60,
			Description: fmt.Sprintf("反讽层递——ch%02d→ch%02d均存在读者超前认知", prevNum, chNum),
		})
	}

	return chains
}

func generateInevitabilityGapText(ch ChapterDef, emotional, causal, retroactive, continuity float64) string {
	var parts []string
	if emotional < 40 {
		parts = append(parts, "情绪权重低——该章节拍本身轻，不易积累命运感")
	} else if emotional >= 70 {
		parts = append(parts, "情绪权重大——关键节拍，承担整书命运负荷")
	}
	if causal < 20 {
		parts = append(parts, "因果中心度低——本章很少参与情节推进")
	} else if causal >= 60 {
		parts = append(parts, "因果中心度高——多条线索在此交汇")
	}
	if retroactive < 20 {
		parts = append(parts, "回溯权重低——缺少伏笔或反讽，未来回看时不易被重新击中")
	} else if retroactive >= 60 {
		parts = append(parts, "回溯权重大——大量伏笔/反讽，后文会重新定义本章意义")
	}
	if continuity < 40 {
		parts = append(parts, "连续性差——线索断裂，孤立于前后章节")
	} else if continuity < 60 {
		parts = append(parts, "连续性一般——线索部分延续但不紧")
	} else {
		parts = append(parts, "连续性好——线索前后衔接紧密")
	}
	if len(parts) == 0 {
		return "各维度均衡，但整体命运感不突出"
	}
	return strings.Join(parts, "；")
}

// round6 rounds to 2 decimal places.
func round6(v float64) float64 {
	return math.Round(v*100) / 100
}

// ── Formatter ────────────────────────────────────────────────────────

// FormatInevitabilityMapShort returns a human-readable summary of the
// inevitability map suitable for CLI output.
func FormatInevitabilityMapShort(r *InevitabilityMapReport) string {
	if r == nil {
		return "Inevitability Map: no data\n"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Inevitability Map (%s)\n", r.Version)
	fmt.Fprintf(&b, "%s\n\n", r.Summary)

	// Chain summary.
	for _, chainType := range []InevitabilityChainType{ChainCausal, ChainEmotional, ChainMisread} {
		links := r.Chains[string(chainType)]
		if len(links) > 0 {
			names := map[InevitabilityChainType]string{
				ChainCausal:    "因果链",
				ChainEmotional: "情绪链",
				ChainMisread:   "误读链",
			}
			fmt.Fprintf(&b, "%s（%d条链接）:\n", names[chainType], len(links))
			for _, link := range links {
				fmt.Fprintf(&b, "  ch%02d → ch%02d (强度%.0f) — %s\n",
					link.FromChapter, link.ToChapter, link.Strength, link.Description)
			}
			fmt.Fprintf(&b, "\n")
		}
	}

	// Priority finalize list.
	if len(r.PriorityFinalize) > 0 {
		fmt.Fprintf(&b, "定稿优先顺序（按FatalismScore升序，最需加强前文命运感）：\n")
		for i, c := range r.PriorityFinalize {
			fmt.Fprintf(&b, "  %d. ch%02d %s — Fatalism=%.0f (情绪=%.0f 因果=%.0f 回溯=%.0f 连续=%.0f)\n",
				i+1, c.Chapter, c.Title, c.FatalismScore,
				c.EmotionalWeight, c.CausalCentrality, c.RetroactiveWeight, c.ChainContinuity)
			fmt.Fprintf(&b, "     最弱链：%s\n", c.WeakestChain)
			if c.GapAnalysis != "" {
				fmt.Fprintf(&b, "     分析：%s\n", c.GapAnalysis)
			}
		}
	} else {
		fmt.Fprintf(&b, "所有章节FatalismScore均≥60——整书命运感结构良好\n")
	}

	// Chain gaps.
	if len(r.ChainGaps) > 0 {
		fmt.Fprintf(&b, "\n链断点（%d处）：\n", len(r.ChainGaps))
		for _, gap := range r.ChainGaps {
			sev := "轻"
			if gap.Severity >= 2 {
				sev = "中"
			}
			if gap.Severity >= 3 {
				sev = "重"
			}
			fmt.Fprintf(&b, "  ch%02d [%s/%s]: %s\n", gap.Chapter, gap.GapType, sev, gap.Description)
		}
	}

	return b.String()
}
