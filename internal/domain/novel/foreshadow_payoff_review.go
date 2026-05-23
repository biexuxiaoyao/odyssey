package noveldomain

import (
	"fmt"
	"sort"
	"strings"
)

const foreshadowPayoffReviewVersion = "foreshadow_payoff_review_v0"

type ForeshadowPayoffReview struct {
	Version               string                  `json:"version"`
	Deterministic         bool                    `json:"deterministic"`
	OverallScore          float64                 `json:"overall_score"`
	ForeshadowPayoffScore float64                 `json:"foreshadow_payoff_score"`
	PayoffRisk            string                  `json:"payoff_risk"`
	SetupVisibilityScore  float64                 `json:"setup_visibility_score"`
	RevealTimingScore     float64                 `json:"reveal_timing_score"`
	EmotionalPayoffScore  float64                 `json:"emotional_payoff_score"`
	UnresolvedPayoffRisk  string                  `json:"unresolved_payoff_risk"`
	Items                 []ForeshadowPayoffItem  `json:"items"`
	Timeline              []ForeshadowPayoffPoint `json:"timeline"`
	UnderpaidShadows      []ForeshadowPayoffItem  `json:"underpaid_shadows"`
	Summary               string                  `json:"summary"`
}

type ForeshadowPayoffItem struct {
	Description          string  `json:"description"`
	SetupChapter         int     `json:"setup_chapter"`
	PayoffChapter        int     `json:"payoff_chapter"`
	PayoffType           string  `json:"payoff_type"`
	SetupVisibility      float64 `json:"setup_visibility"`
	RevealTiming         float64 `json:"reveal_timing"`
	EmotionalPayoff      float64 `json:"emotional_payoff"`
	PayoffScore          float64 `json:"payoff_score"`
	UnresolvedReaderRisk string  `json:"unresolved_reader_risk"`
	FinalAuditStatus     string  `json:"final_audit_status,omitempty"`
}

type ForeshadowPayoffPoint struct {
	Description   string  `json:"description"`
	SetupChapter  int     `json:"setup_chapter"`
	PayoffChapter int     `json:"payoff_chapter"`
	Score         float64 `json:"score"`
	Risk          string  `json:"risk"`
}

var foreshadowSetupMarkers = []string{"伏笔", "铺垫", "第一次", "留下", "出现", "提到", "看见", "记得"}
var foreshadowRevealMarkers = []string{"揭示", "知道", "明白", "终于", "承认", "重现", "回响", "真相"}
var foreshadowEmotionalPayoffMarkers = []string{"回响", "释然", "继续活着", "不疼", "承认", "明白", "终于", "哭", "笑"}

func (p *Plugin) EvaluateForeshadowPayoffReview(report *FinalAuditReport) *ForeshadowPayoffReview {
	items := p.buildForeshadowPayoffItems(report)
	review := &ForeshadowPayoffReview{
		Version:       foreshadowPayoffReviewVersion,
		Deterministic: true,
		Items:         items,
	}
	review.Timeline = buildForeshadowPayoffTimeline(items)
	review.UnderpaidShadows = underpaidForeshadowItems(items)
	review.SetupVisibilityScore = averageForeshadowMetric(items, func(item ForeshadowPayoffItem) float64 { return item.SetupVisibility * 100 })
	review.RevealTimingScore = averageForeshadowMetric(items, func(item ForeshadowPayoffItem) float64 { return item.RevealTiming * 100 })
	review.EmotionalPayoffScore = averageForeshadowMetric(items, func(item ForeshadowPayoffItem) float64 { return item.EmotionalPayoff * 100 })
	review.OverallScore = foreshadowOverallScore(items)
	review.ForeshadowPayoffScore = review.OverallScore
	review.UnresolvedPayoffRisk = unresolvedForeshadowRisk(items)
	review.PayoffRisk = foreshadowPayoffRisk(review)
	review.Summary = fmt.Sprintf("Foreshadow payoff review: %.1f/100, risk %s, underpaid shadows %d", review.OverallScore, review.PayoffRisk, len(review.UnderpaidShadows))
	return review
}

func (p *Plugin) buildForeshadowPayoffItems(report *FinalAuditReport) []ForeshadowPayoffItem {
	defs := p.qualityChapterDefs()
	items := make([]ForeshadowPayoffItem, 0)
	seen := make(map[string]bool)
	for _, def := range defs {
		for _, shadow := range def.Foreshadowing {
			item := p.evaluateForeshadowPayoffItem(shadow.Description, shadow.PlantedChapter, shadow.PayoffChapter, shadow.Status)
			key := foreshadowKey(item.Description, item.SetupChapter, item.PayoffChapter)
			items = append(items, item)
			seen[key] = true
		}
	}
	if report != nil {
		for _, gap := range report.UnresolvedForeshadowing {
			item := p.evaluateForeshadowPayoffItem(gap.Description, gap.PlantedChapter, gap.PayoffChapter, gap.Status)
			item.FinalAuditStatus = gap.Status
			item.UnresolvedReaderRisk = "high"
			item.PayoffScore = round2(item.PayoffScore * 0.65)
			key := foreshadowKey(item.Description, item.SetupChapter, item.PayoffChapter)
			if seen[key] {
				for i := range items {
					if foreshadowKey(items[i].Description, items[i].SetupChapter, items[i].PayoffChapter) == key {
						items[i] = item
						break
					}
				}
				continue
			}
			items = append(items, item)
			seen[key] = true
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].SetupChapter == items[j].SetupChapter {
			if items[i].PayoffChapter == items[j].PayoffChapter {
				return items[i].Description < items[j].Description
			}
			return items[i].PayoffChapter < items[j].PayoffChapter
		}
		return items[i].SetupChapter < items[j].SetupChapter
	})
	return items
}

func (p *Plugin) evaluateForeshadowPayoffItem(description string, setupChapter, payoffChapter int, status string) ForeshadowPayoffItem {
	setupSeed := p.foreshadowChapterSeed(setupChapter, description)
	payoffSeed := p.foreshadowChapterSeed(payoffChapter, description)
	setupVisibility := round4(clamp01(float64(countAny(setupSeed, append(foreshadowSetupMarkers, strings.Fields(description)...))) / 3))
	payoffHits := countAny(payoffSeed, append(foreshadowRevealMarkers, strings.Fields(description)...))
	emotionalHits := countAny(payoffSeed, foreshadowEmotionalPayoffMarkers)
	item := ForeshadowPayoffItem{
		Description:      description,
		SetupChapter:     setupChapter,
		PayoffChapter:    payoffChapter,
		PayoffType:       foreshadowPayoffType(description),
		SetupVisibility:  setupVisibility,
		RevealTiming:     foreshadowRevealTimingScore(setupChapter, payoffChapter, len(p.chapters)),
		EmotionalPayoff:  round4(clamp01(float64(payoffHits+emotionalHits) / 4)),
		FinalAuditStatus: status,
	}
	item.PayoffScore = foreshadowItemScore(item)
	item.UnresolvedReaderRisk = foreshadowItemRisk(item)
	return item
}

func (p *Plugin) foreshadowChapterSeed(chapter int, description string) string {
	if chapter <= 0 {
		return description
	}
	defs := p.qualityChapterDefs()
	seed := description
	if chapter <= len(defs) {
		def := defs[chapter-1]
		seed += " " + def.Title + " " + def.EmotionalTarget + " " + strings.Join(def.KeyDetails, " ")
	}
	if chapter <= len(p.chapters) {
		seed += " " + p.chapters[chapter-1]
	}
	return seed
}

func foreshadowRevealTimingScore(setupChapter, payoffChapter, total int) float64 {
	if setupChapter <= 0 || payoffChapter <= 0 || total <= 0 {
		return 0.35
	}
	if payoffChapter < setupChapter {
		return 0.15
	}
	gap := payoffChapter - setupChapter
	if gap == 0 {
		return 0.45
	}
	span := float64(gap) / float64(total)
	return round4(clamp01(0.45 + span*0.9))
}

func foreshadowItemScore(item ForeshadowPayoffItem) float64 {
	return round2(clamp01(item.SetupVisibility*0.3+item.RevealTiming*0.25+item.EmotionalPayoff*0.45) * 100)
}

func foreshadowItemRisk(item ForeshadowPayoffItem) string {
	if item.FinalAuditStatus != "" && item.FinalAuditStatus != "resolved" && item.FinalAuditStatus != "paid" {
		return "high"
	}
	if item.PayoffScore < 35 || item.EmotionalPayoff < 0.2 {
		return "high"
	}
	if item.PayoffScore < 60 || item.SetupVisibility < 0.25 || item.RevealTiming < 0.45 {
		return "medium"
	}
	return "low"
}

func foreshadowPayoffType(description string) string {
	switch {
	case countAny(description, []string{"保温杯", "砂锅", "伞", "信", "日记", "药方"}) > 0:
		return "object"
	case countAny(description, []string{"宋晚", "江辞", "苏念北", "关系", "问过", "重逢"}) > 0:
		return "relationship"
	case countAny(description, []string{"药味", "宝塔路", "南京", "冬天", "米兰"}) > 0:
		return "motif"
	default:
		return "plot"
	}
}

func buildForeshadowPayoffTimeline(items []ForeshadowPayoffItem) []ForeshadowPayoffPoint {
	points := make([]ForeshadowPayoffPoint, 0, len(items))
	for _, item := range items {
		points = append(points, ForeshadowPayoffPoint{Description: item.Description, SetupChapter: item.SetupChapter, PayoffChapter: item.PayoffChapter, Score: item.PayoffScore, Risk: item.UnresolvedReaderRisk})
	}
	return points
}

func underpaidForeshadowItems(items []ForeshadowPayoffItem) []ForeshadowPayoffItem {
	underpaid := make([]ForeshadowPayoffItem, 0)
	for _, item := range items {
		if item.UnresolvedReaderRisk != "low" || item.PayoffScore < 60 {
			underpaid = append(underpaid, item)
		}
	}
	sort.Slice(underpaid, func(i, j int) bool {
		if underpaid[i].PayoffScore == underpaid[j].PayoffScore {
			return underpaid[i].Description < underpaid[j].Description
		}
		return underpaid[i].PayoffScore < underpaid[j].PayoffScore
	})
	return underpaid
}

func averageForeshadowMetric(items []ForeshadowPayoffItem, value func(ForeshadowPayoffItem) float64) float64 {
	if len(items) == 0 {
		return 100
	}
	var total float64
	for _, item := range items {
		total += value(item)
	}
	return round2(total / float64(len(items)))
}

func foreshadowOverallScore(items []ForeshadowPayoffItem) float64 {
	return averageForeshadowMetric(items, func(item ForeshadowPayoffItem) float64 { return item.PayoffScore })
}

func unresolvedForeshadowRisk(items []ForeshadowPayoffItem) string {
	high := 0
	medium := 0
	for _, item := range items {
		switch item.UnresolvedReaderRisk {
		case "high":
			high++
		case "medium":
			medium++
		}
	}
	if high > 0 {
		return "high"
	}
	if medium > 0 {
		return "medium"
	}
	return "low"
}

func foreshadowPayoffRisk(review *ForeshadowPayoffReview) string {
	if review.OverallScore < 45 || review.UnresolvedPayoffRisk == "high" {
		return "high"
	}
	if review.OverallScore < 65 || review.UnresolvedPayoffRisk == "medium" || len(review.UnderpaidShadows) > 0 {
		return "medium"
	}
	return "low"
}

func buildForeshadowPayoffRecommendations(review *ForeshadowPayoffReview) []QualityRecommendation {
	if review == nil {
		return nil
	}
	recommendations := make([]QualityRecommendation, 0)
	for _, item := range review.UnderpaidShadows {
		recommendations = append(recommendations, QualityRecommendation{Priority: riskPriority(item.UnresolvedReaderRisk), Category: "foreshadow_payoff", Chapter: item.PayoffChapter, Message: fmt.Sprintf("Pay off foreshadowing %q: setup %.1f%%, timing %.1f%%, emotional payoff %.1f%%.", item.Description, item.SetupVisibility*100, item.RevealTiming*100, item.EmotionalPayoff*100)})
	}
	return recommendations
}

func foreshadowKey(description string, setupChapter, payoffChapter int) string {
	return fmt.Sprintf("%s:%d:%d", description, setupChapter, payoffChapter)
}
