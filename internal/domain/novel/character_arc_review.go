package noveldomain

import (
	"fmt"
	"sort"
	"strings"
)

const characterArcReviewVersion = "character_arc_review_v0"

type CharacterArcReview struct {
	Version              string                 `json:"version"`
	Deterministic        bool                   `json:"deterministic"`
	OverallScore         float64                `json:"overall_score"`
	CharacterArcScore    float64                `json:"character_arc_score"`
	CharacterArcRisk     string                 `json:"character_arc_risk"`
	CharacterReports     []CharacterArcReport   `json:"character_reports"`
	ChapterReports       []CharacterBeatReport  `json:"chapter_reports"`
	CharacterChangeCurve []CharacterGrowthPoint `json:"character_change_curve"`
	WeakestBeats         []CharacterBeatReport  `json:"weakest_beats"`
	StalledCharacterArcs []CharacterArcReport   `json:"stalled_character_arcs"`
	Summary              string                 `json:"summary"`
}

type CharacterArcReport struct {
	Character         string  `json:"character"`
	Function          string  `json:"function"`
	Desire            string  `json:"desire"`
	Fear              string  `json:"fear"`
	Wound             string  `json:"wound"`
	Choice            string  `json:"choice"`
	Change            string  `json:"change"`
	PresenceChapters  []int   `json:"presence_chapters"`
	POVChapters       []int   `json:"pov_chapters"`
	PresenceRatio     float64 `json:"presence_ratio"`
	AgencyScore       float64 `json:"agency_score"`
	VoiceScore        float64 `json:"voice_score"`
	ChoiceScore       float64 `json:"choice_score"`
	CausalGrowthScore float64 `json:"causal_growth_score"`
	ArcScore          float64 `json:"arc_score"`
	Risk              string  `json:"risk"`
}

type CharacterBeatReport struct {
	Chapter         int      `json:"chapter"`
	Title           string   `json:"title"`
	Character       string   `json:"character"`
	ExpectedState   string   `json:"expected_state"`
	POV             bool     `json:"pov"`
	PresenceScore   float64  `json:"presence_score"`
	AgencyScore     float64  `json:"agency_score"`
	VoiceAlignment  float64  `json:"voice_alignment"`
	ChoiceMarkerHit int      `json:"choice_marker_hit"`
	ChangeMarkerHit int      `json:"change_marker_hit"`
	BeatScore       float64  `json:"beat_score"`
	BeatRisk        string   `json:"beat_risk"`
	Notes           []string `json:"notes"`
}

type CharacterGrowthPoint struct {
	Character string  `json:"character"`
	Chapter   int     `json:"chapter"`
	Title     string  `json:"title"`
	State     string  `json:"state"`
	Score     float64 `json:"score"`
}

type characterArcDefinition struct {
	Name          string
	Function      string
	Desire        string
	Fear          string
	Wound         string
	Choice        string
	Change        string
	Presence      []string
	Agency        []string
	Voice         []string
	ChoiceMarkers []string
	ChangeMarkers []string
}

var requiredCharacterArcs = []characterArcDefinition{
	{Name: "宋晚", Function: "主角/关系与自我选择轴", Desire: "被理解但不追问", Fear: "人离开后无法承受", Wound: "病弱与被缺席经验", Choice: "不再只用不追来保护自己", Change: "从不追问到愿意知道并继续活着", Presence: []string{"宋晚", "她", "药罐子", "心脏", "喝药"}, Agency: []string{"问", "说", "停下", "选择", "决定", "知道", "承认", "不追", "留下"}, Voice: []string{"不问", "不追", "习惯了", "知道", "苦不苦", "心口", "药味"}, ChoiceMarkers: []string{"问", "选择", "决定", "承认", "知道", "不追", "留下"}, ChangeMarkers: []string{"明白", "终于", "继续活着", "释然", "不疼", "回响"}},
	{Name: "江辞", Function: "对照角色/回避与迟到承认轴", Desire: "靠近但不拖累", Fear: "自己的病味和缺席伤害她", Wound: "孤立、病弱与不可说", Choice: "从回避保护转向承认与回应", Change: "从沉默退缩到留下可被理解的回响", Presence: []string{"江辞", "他", "哮喘", "日记", "缺席"}, Agency: []string{"等", "递", "走", "回头", "离开", "保护", "承认", "问过", "写"}, Voice: []string{"没说", "不敢", "等", "苦不苦", "问过", "承认", "缺席"}, ChoiceMarkers: []string{"等", "递", "离开", "保护", "承认", "问过", "写"}, ChangeMarkers: []string{"终于", "问过", "承认", "回响", "重逢", "知道"}},
	{Name: "苏念北", Function: "旁观者/真相载体与边界轴", Desire: "守住事实也守住边界", Fear: "过度介入替代当事人的选择", Wound: "旁观迟到与无力", Choice: "只递交必要真相，不替任何人解释", Change: "从旁观到克制见证", Presence: []string{"苏念北", "念北", "旁观", "见证", "真相"}, Agency: []string{"告诉", "递", "看见", "见证", "保留", "没有解释", "尊重"}, Voice: []string{"真相", "旁观", "不解释", "知道", "见证", "尊重"}, ChoiceMarkers: []string{"告诉", "递", "保留", "没有解释", "尊重"}, ChangeMarkers: []string{"见证", "明白", "克制", "边界", "不替"}},
}

func (p *Plugin) EvaluateCharacterArcReview() *CharacterArcReview {
	defs := p.qualityChapterDefs()
	beats := make([]CharacterBeatReport, 0, len(p.chapters)*len(requiredCharacterArcs))
	for i, text := range p.chapters {
		chapterNum := i + 1
		def := ChapterDef{Number: chapterNum, Title: fmt.Sprintf("第%d章", chapterNum)}
		if i < len(defs) {
			def = defs[i]
		}
		for _, arc := range requiredCharacterArcs {
			beats = append(beats, evaluateCharacterBeat(def, text, arc))
		}
	}
	characterReports := buildCharacterArcReports(beats, len(p.chapters))
	review := &CharacterArcReview{
		Version:          characterArcReviewVersion,
		Deterministic:    true,
		CharacterReports: characterReports,
		ChapterReports:   beats,
	}
	review.CharacterChangeCurve = buildCharacterChangeCurve(beats)
	review.WeakestBeats = weakestCharacterBeats(beats, 5)
	review.StalledCharacterArcs = stalledCharacterArcs(characterReports)
	review.OverallScore = characterArcOverallScore(characterReports)
	review.CharacterArcScore = review.OverallScore
	review.CharacterArcRisk = characterArcRisk(review)
	review.Summary = fmt.Sprintf("Character arc review: %.1f/100, risk %s, stalled arcs %d", review.OverallScore, review.CharacterArcRisk, len(review.StalledCharacterArcs))
	return review
}

func evaluateCharacterBeat(def ChapterDef, text string, arc characterArcDefinition) CharacterBeatReport {
	seed := def.Title + " " + def.POV + " " + def.EmotionalTarget + " " + strings.Join(def.KeyDetails, " ") + " " + text
	charState, pov := characterStateInChapter(def, arc.Name)
	presence := characterPresenceScore(seed, def, arc)
	agency := round4(clamp01(float64(countAny(seed, arc.Agency)) / 4))
	voice := characterVoiceAlignment(seed, charState, arc)
	choiceHits := countAny(seed, arc.ChoiceMarkers)
	changeHits := countAny(seed, arc.ChangeMarkers)
	report := CharacterBeatReport{
		Chapter:         def.Number,
		Title:           def.Title,
		Character:       arc.Name,
		ExpectedState:   charState,
		POV:             pov,
		PresenceScore:   presence,
		AgencyScore:     agency,
		VoiceAlignment:  voice,
		ChoiceMarkerHit: choiceHits,
		ChangeMarkerHit: changeHits,
	}
	report.BeatScore = characterBeatScore(report)
	report.BeatRisk = characterBeatRisk(report)
	report.Notes = characterBeatNotes(report)
	return report
}

func characterStateInChapter(def ChapterDef, name string) (string, bool) {
	for _, character := range def.Characters {
		if character.Name == name {
			return character.State, character.POV
		}
	}
	if strings.Contains(def.POV, name) {
		return def.EmotionalTarget, true
	}
	return "not_planned", false
}

func characterPresenceScore(seed string, def ChapterDef, arc characterArcDefinition) float64 {
	planned := false
	for _, character := range def.Characters {
		if character.Name == arc.Name {
			planned = true
			break
		}
	}
	if strings.Contains(def.POV, arc.Name) {
		planned = true
	}
	hits := countAny(seed, arc.Presence)
	if planned && hits == 0 {
		return 0.45
	}
	if !planned && hits == 0 {
		return 0
	}
	base := 3.0
	if planned {
		base = 2
	}
	return round4(clamp01(float64(hits) / base))
}

func characterVoiceAlignment(seed, state string, arc characterArcDefinition) float64 {
	hits := countAny(seed+" "+state, arc.Voice)
	if state == "not_planned" && hits == 0 {
		return 0
	}
	return round4(clamp01(float64(hits) / 3))
}

func characterBeatScore(report CharacterBeatReport) float64 {
	choiceScore := clamp01(float64(report.ChoiceMarkerHit) / 2)
	changeScore := clamp01(float64(report.ChangeMarkerHit) / 2)
	povBonus := 0.0
	if report.POV {
		povBonus = 5
	}
	return round2(clamp01((report.PresenceScore*25+report.AgencyScore*25+report.VoiceAlignment*20+choiceScore*15+changeScore*10+povBonus)/100) * 100)
}

func characterBeatRisk(report CharacterBeatReport) string {
	if report.ExpectedState != "not_planned" && (report.BeatScore < 35 || report.PresenceScore < 0.4) {
		return "high"
	}
	if report.ExpectedState != "not_planned" && (report.BeatScore < 60 || report.AgencyScore < 0.2 || report.VoiceAlignment < 0.2) {
		return "medium"
	}
	return "low"
}

func characterBeatNotes(report CharacterBeatReport) []string {
	notes := make([]string, 0)
	if report.ExpectedState != "not_planned" && report.PresenceScore < 0.4 {
		notes = append(notes, "计划出现的人物在正文/目标中存在感不足")
	}
	if report.ExpectedState != "not_planned" && report.AgencyScore < 0.2 {
		notes = append(notes, "人物主动选择或行动信号不足")
	}
	if report.ExpectedState != "not_planned" && report.VoiceAlignment < 0.2 {
		notes = append(notes, "人物声音与弧线关键词对齐不足")
	}
	if report.ExpectedState != "not_planned" && report.ChoiceMarkerHit == 0 {
		notes = append(notes, "关键选择信号不足，成长因果可能偏弱")
	}
	if len(notes) == 0 {
		notes = append(notes, "人物功能、声音和行动信号基本匹配")
	}
	return notes
}

func buildCharacterArcReports(beats []CharacterBeatReport, chapterCount int) []CharacterArcReport {
	reports := make([]CharacterArcReport, 0, len(requiredCharacterArcs))
	for _, arc := range requiredCharacterArcs {
		presence := make([]int, 0)
		povChapters := make([]int, 0)
		var agency, voice, choice, growth float64
		count := 0
		for _, beat := range beats {
			if beat.Character != arc.Name {
				continue
			}
			if beat.PresenceScore > 0 {
				presence = append(presence, beat.Chapter)
			}
			if beat.POV {
				povChapters = append(povChapters, beat.Chapter)
			}
			agency += beat.AgencyScore
			voice += beat.VoiceAlignment
			choice += clamp01(float64(beat.ChoiceMarkerHit) / 2)
			growth += clamp01(float64(beat.ChangeMarkerHit) / 2)
			count++
		}
		if count == 0 {
			count = 1
		}
		presenceRatio := 0.0
		if chapterCount > 0 {
			presenceRatio = round4(float64(len(presence)) / float64(chapterCount))
		}
		report := CharacterArcReport{
			Character:         arc.Name,
			Function:          arc.Function,
			Desire:            arc.Desire,
			Fear:              arc.Fear,
			Wound:             arc.Wound,
			Choice:            arc.Choice,
			Change:            arc.Change,
			PresenceChapters:  presence,
			POVChapters:       povChapters,
			PresenceRatio:     presenceRatio,
			AgencyScore:       round4(agency / float64(count)),
			VoiceScore:        round4(voice / float64(count)),
			ChoiceScore:       round4(choice / float64(count)),
			CausalGrowthScore: round4(growth / float64(count)),
		}
		report.ArcScore = characterArcReportScore(report)
		report.Risk = characterArcReportRisk(report)
		reports = append(reports, report)
	}
	return reports
}

func characterArcReportScore(report CharacterArcReport) float64 {
	return round2(clamp01(report.PresenceRatio*0.2+report.AgencyScore*0.25+report.VoiceScore*0.2+report.ChoiceScore*0.2+report.CausalGrowthScore*0.15) * 100)
}

func characterArcReportRisk(report CharacterArcReport) string {
	if report.ArcScore < 35 || report.PresenceRatio == 0 {
		return "high"
	}
	if report.ArcScore < 60 || report.ChoiceScore < 0.15 || report.CausalGrowthScore < 0.12 {
		return "medium"
	}
	return "low"
}

func buildCharacterChangeCurve(beats []CharacterBeatReport) []CharacterGrowthPoint {
	points := make([]CharacterGrowthPoint, 0, len(beats))
	for _, beat := range beats {
		if beat.PresenceScore == 0 && beat.ExpectedState == "not_planned" {
			continue
		}
		points = append(points, CharacterGrowthPoint{Character: beat.Character, Chapter: beat.Chapter, Title: beat.Title, State: beat.ExpectedState, Score: beat.BeatScore})
	}
	return points
}

func weakestCharacterBeats(beats []CharacterBeatReport, n int) []CharacterBeatReport {
	weak := make([]CharacterBeatReport, 0)
	for _, beat := range beats {
		if beat.ExpectedState != "not_planned" {
			weak = append(weak, beat)
		}
	}
	sort.Slice(weak, func(i, j int) bool {
		if weak[i].BeatScore == weak[j].BeatScore {
			if weak[i].Chapter == weak[j].Chapter {
				return weak[i].Character < weak[j].Character
			}
			return weak[i].Chapter < weak[j].Chapter
		}
		return weak[i].BeatScore < weak[j].BeatScore
	})
	if len(weak) < n {
		return weak
	}
	return weak[:n]
}

func stalledCharacterArcs(reports []CharacterArcReport) []CharacterArcReport {
	stalled := make([]CharacterArcReport, 0)
	for _, report := range reports {
		if report.Risk != "low" || report.ChoiceScore < 0.15 || report.CausalGrowthScore < 0.12 {
			stalled = append(stalled, report)
		}
	}
	return stalled
}

func characterArcOverallScore(reports []CharacterArcReport) float64 {
	if len(reports) == 0 {
		return 100
	}
	var total float64
	for _, report := range reports {
		total += report.ArcScore
	}
	return round2(total / float64(len(reports)))
}

func characterArcRisk(review *CharacterArcReview) string {
	if review.OverallScore < 45 {
		return "high"
	}
	for _, report := range review.CharacterReports {
		if report.Risk == "high" {
			return "high"
		}
	}
	if review.OverallScore < 65 || len(review.StalledCharacterArcs) > 0 {
		return "medium"
	}
	return "low"
}

func buildCharacterArcRecommendations(review *CharacterArcReview) []QualityRecommendation {
	if review == nil {
		return nil
	}
	recommendations := make([]QualityRecommendation, 0)
	for _, arc := range review.StalledCharacterArcs {
		recommendations = append(recommendations, QualityRecommendation{Priority: riskPriority(arc.Risk), Category: "character_arc", Message: fmt.Sprintf("Repair %s arc: agency %.1f%%, choice %.1f%%, growth %.1f%%.", arc.Character, arc.AgencyScore*100, arc.ChoiceScore*100, arc.CausalGrowthScore*100)})
	}
	for _, beat := range review.WeakestBeats {
		if beat.BeatRisk == "low" {
			continue
		}
		recommendations = append(recommendations, QualityRecommendation{Priority: riskPriority(beat.BeatRisk), Category: "character_beat", Chapter: beat.Chapter, Title: beat.Title, Message: fmt.Sprintf("Strengthen %s in ch%02d: beat %.1f, agency %.1f%%, voice %.1f%%.", beat.Character, beat.Chapter, beat.BeatScore, beat.AgencyScore*100, beat.VoiceAlignment*100)})
	}
	return recommendations
}
