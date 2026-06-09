package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/odyssey-ai/odyssey/internal/quality"
	"os"
	"path/filepath"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/knowledge"
)

// NovelSeedData holds all 7 seed sections loaded from character_seed.json.
type NovelSeedData struct {
	Characters     []map[string]any `json:"characters"`
	PlotThreads    []map[string]any `json:"plot_threads"`
	Objects        []map[string]any `json:"objects"`
	Foreshadowing  []map[string]any `json:"foreshadowing"`
	NarrativeGoals []map[string]any `json:"narrative_goals"`
	MetaBeliefs    []map[string]any `json:"meta_beliefs"`
	WorldFacts     []map[string]any `json:"world_facts"`
}

// ── Loading ─────────────────────────────────────────────────────────

// LoadNovelData loads chapters.json and character_seed.json from dataDir.
//
// Directory layout (tried in order):
//   - v2 (packs): <dataDir>/packs/novel/chapters.json
//   - v1 (flat):  <dataDir>/chapters.json
//
// character_seed.json follows the same v2→v1 resolution, but its absence
// is non-fatal: a nil seed is returned alongside a warning sent to stderr.
// chapters.json is required; a clear error is returned when it is missing
// in both locations.
func LoadNovelData(dataDir string) ([]ChapterDef, *NovelSeedData, error) {
	chaptersPath := resolvePath(dataDir, "chapters.json")
	chapters, err := loadChaptersJSON(chaptersPath)
	if err != nil {
		return nil, nil, fmt.Errorf("load chapters: %w", err)
	}

	seedPath := resolvePath(dataDir, "character_seed.json")
	seedData, err := loadCharacterSeedJSON(seedPath)
	if err != nil {
		// Non-fatal: log the warning but continue with nil seed.
		fmt.Fprintf(os.Stderr, "⚠ character_seed.json not found at %s — continuing without seed data\n", seedPath)
		return chapters, nil, nil
	}
	return chapters, seedData, nil
}

// resolvePath tries v2 then v1 layout for a given filename.
func resolvePath(dataDir, filename string) string {
	v2 := filepath.Join(dataDir, "packs", "novel", filename)
	if _, err := os.Stat(v2); err == nil {
		return v2
	}
	return filepath.Join(dataDir, filename)
}

// LoadChapterContextPacket loads a ChapterContextPacket from compiled
// chapter_context/chNN.json in dataDir. Missing/invalid returns nil (graceful deg).
func LoadChapterContextPacket(dataDir string, chapter int) *ChapterContextPacket {
	if dataDir == "" || chapter <= 0 {
		return nil
	}
	paths := []string{
		filepath.Join(dataDir, "chapter_context", fmt.Sprintf("ch%02d.json", chapter)),
		filepath.Join(dataDir, "chapter_context", fmt.Sprintf("ch%d.json", chapter)),
	}
	var data []byte
	var err error
	for _, p := range paths {
		data, err = os.ReadFile(p)
		if err == nil {
			break
		}
	}
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "\u26a0 chapter_context/ch%02d.json read error: %v\n", chapter, err)
		}
		return nil
	}
	var packet ChapterContextPacket
	if err := json.Unmarshal(data, &packet); err != nil {
		fmt.Fprintf(os.Stderr, "\u26a0 chapter_context/ch%02d.json unmarshal error: %v\n", chapter, err)
		return nil
	}
	return &packet
}

// ── ProseStyle types (LoaderProseStyle, etc.) ──────────────────────────────

// ProseGlobalRule is a single entry in prose_style.json's global_rules array.
type ProseGlobalRule struct {
	ConstraintID   string   `json:"constraint_id"`
	Description    string   `json:"description"`
	Priority       string   `json:"priority"`
	CountCheck     bool     `json:"count_check"`
	MaxOccurrences int      `json:"max_occurrences"`
	POVBan         []string `json:"pov_ban"`
}

// ProseCharacterVoice is a single entry in prose_style.json's character_voices object.
type ProseCharacterVoice struct {
	Name           string `json:"name"`
	NarrativeVoice string `json:"narrative_voice"`
}

// NovelProseStyle holds prose style rules loaded from packs/novel/prose_style.json.
type NovelProseStyle struct {
	GlobalRules      []ProseGlobalRule              `json:"global_rules"`
	ChapterForbidden map[string][]string            `json:"chapter_forbidden"`
	CharacterVoices  map[string]ProseCharacterVoice `json:"character_voices"`
}

// ── QualityContract types (LoaderQualityContract) ──────────────────────────

// NovelQualityContract holds the loaded quality_contract.json data.
// NovelQualityContractRule is a single rule in quality_contract.json.
type NovelQualityContractRule struct {
	RuleID       string `json:"rule_id"`
	Owner        string `json:"owner"`
	RuleType     string `json:"rule_type"`
	Severity     string `json:"severity"`
	ProfileScope string `json:"profile_scope"`
	Description  string `json:"description"`
	Source       string `json:"source"`
	LegacyRef    string `json:"legacy_ref"`
}

// NovelQualityContract holds the loaded quality_contract.json data.
type NovelQualityContract struct {
	SchemaVersion   string                     `json:"schema_version"`
	WorldID         string                     `json:"world_id"`
	ProfileID       string                     `json:"profile_id"`
	WorldDepth      string                     `json:"world_depth"`
	Rules           []NovelQualityContractRule `json:"rules"`
	LegacyContracts map[string]any             `json:"legacy_contracts"`
}

// QualityContractSummary holds a summary of quality contract state in a quality report.
type QualityContractSummary struct {
	Loaded             bool     `json:"loaded"`
	SchemaVersion      string   `json:"schema_version"`
	RuleCount          int      `json:"rule_count"`
	MappedFailureCount int      `json:"mapped_failure_count"`
	UnmappedRules      []string `json:"unmapped_rules"`
}

// ── PromisePlan types (LoaderPromisePlan) ──────────────────────────────────

// NovelPromise is a single promise entry in promise_plan.json.
type NovelPromise struct {
	PromiseID          string   `json:"promise_id"`
	Description        string   `json:"description"`
	CreatedChapter     int      `json:"created_chapter"`
	ExpectedResolution int      `json:"expected_resolution"`
	PromiseType        string   `json:"promise_type"`
	Weight             float64  `json:"weight"`
	Referents          []string `json:"referents"`
}

// NovelForceBehavior is a single behavior entry in a force_arc.
type NovelForceBehavior struct {
	Chapter     int    `json:"chapter"`
	Description string `json:"description"`
}

// IntensityPoint is a single intensity measurement at a given tick.
type IntensityPoint struct {
	Tick  int     `json:"tick"`
	Value float64 `json:"value"`
}

// NovelForceArcOwners handles "owner" being either a string or an array of strings.
type NovelForceArcOwners struct {
	Owners []string
}

func (o *NovelForceArcOwners) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		o.Owners = []string{s}
		return nil
	}
	var arr []string
	if err := json.Unmarshal(data, &arr); err != nil {
		return err
	}
	o.Owners = arr
	return nil
}

// NovelForceArc is a single force_arc entry in promise_plan.json.
type NovelForceArc struct {
	ForceID           string               `json:"force_id"`
	Name              string               `json:"name"`
	Description       string               `json:"description"`
	Owner             NovelForceArcOwners  `json:"owner"`
	Direction         string               `json:"direction"`
	ResolutionChapter int                  `json:"resolution_chapter"`
	ResolveType       string               `json:"resolve_type"`
	Behaviors         []NovelForceBehavior `json:"behaviors"`
	// IntensityCurve is the per-chapter intensity curve for this force arc.
	IntensityCurve    []IntensityPoint     `json:"intensity_curve"`
}

// OwnerIDs returns the owner identifiers for this force arc.
func (fa *NovelForceArc) OwnerIDs() []string {
	return fa.Owner.Owners
}

// NovelPromisePlan holds the loaded promise_plan.json data.
type NovelPromisePlan struct {
	Promises  []NovelPromise  `json:"promises"`
	ForceArcs []NovelForceArc `json:"force_arcs"`
}

// PromisePlanSummary holds a summary of promise_plan state in a quality report.
type PromisePlanSummary struct {
	Loaded                    bool                `json:"loaded"`
	PromiseCount              int                 `json:"promise_count"`
	ForceArcCount             int                 `json:"force_arc_count"`
	HighWeightPromiseCount    int                 `json:"high_weight_promise_count"`
	HighWeightPromises        []HighWeightPromise `json:"high_weight_promises"`
	ResolutionChapters        []int               `json:"resolution_chapters"`
	ForceArcsWithBehaviors    int                 `json:"force_arcs_with_behaviors"`
	ForceArcsWithoutBehaviors []string            `json:"force_arcs_without_behaviors"`
}

// HighWeightPromise is a summary entry for a high-weight promise (weight >= 0.8).
type HighWeightPromise struct {
	PromiseID          string  `json:"promise_id"`
	ExpectedResolution int     `json:"expected_resolution"`
	Weight             float64 `json:"weight"`
	PromiseType        string  `json:"promise_type"`
}

func loadChaptersJSON(path string) ([]ChapterDef, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("chapters.json not found at %s", path)
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	// Always use map-based unmarshalling because JSON uses snake_case keys
	// (key_details, beat_type) that Go's json.Unmarshal cannot match to
	// PascalCase struct fields (KeyDetails, BeatType).
	var raw []map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal %s: %w", path, err)
	}
	chapters := make([]ChapterDef, 0, len(raw))
	for _, r := range raw {
		chapters = append(chapters, mapToChapterDef(r))
	}
	return chapters, nil
}

func loadCharacterSeedJSON(path string) (*NovelSeedData, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("character_seed.json not found at %s", path)
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var seed NovelSeedData
	if err := json.Unmarshal(data, &seed); err != nil {
		return nil, fmt.Errorf("unmarshal %s: %w", path, err)
	}
	return &seed, nil
}

// ── ChapterDef from map ─────────────────────────────────────────────

func mapToChapterDef(m map[string]any) ChapterDef {
	ch := ChapterDef{
		Number:          intFromMap(m, "number", 0),
		Title:           strFromMap(m, "title", ""),
		Volume:          strFromMap(m, "volume", ""),
		VolumeNum:       intFromMap(m, "volume_num", 0),
		TimeLabel:       strFromMap(m, "time_label", ""),
		POV:             strFromMap(m, "pov", ""),
		WordTarget:      intFromMap(m, "word_target", 6000),
		EmotionalTarget: strFromMap(m, "emotional_target", ""),
		Purpose:         strFromMap(m, "purpose", ""),
		BeatType:        strFromMap(m, "beat_type", ""),
		MonoNoAware:     strFromMap(m, "mono_no_aware", ""),
		JayChouSong:     strFromMap(m, "jay_chou_song", ""),
		JayChouUsage:    strFromMap(m, "jay_chou_usage", ""),
	}
	if kd, ok := m["key_details"].([]any); ok {
		for _, v := range kd {
			if s, ok := v.(string); ok {
				ch.KeyDetails = append(ch.KeyDetails, s)
			}
		}
	}
	if cons, ok := m["constraints"].([]any); ok {
		for _, v := range cons {
			if s, ok := v.(string); ok {
				ch.Constraints = append(ch.Constraints, s)
			}
		}
	}
	if sl, ok := m["scent_level"].(float64); ok {
		ch.ScentLevel = sl
	} else {
		ch.ScentLevel = -1.0
	}
	// Fallback: if Constraints is empty but ForbiddenMoves exists, use it; otherwise use default
	if len(ch.Constraints) == 0 {
		if fm, ok := m["ForbiddenMoves"].([]any); ok {
			for _, v := range fm {
				if s, ok := v.(string); ok {
					ch.Constraints = append(ch.Constraints, s)
				}
			}
		}
	}
	// Final fallback: ensure at least one constraint
	if len(ch.Constraints) == 0 {
		ch.Constraints = []string{"不直接解释人物感受", "不说破人物之间的关系"}
	}
	return ch
}

func intFromMap(m map[string]any, key string, def int) int {
	if v, ok := m[key].(float64); ok {
		return int(v)
	}
	return def
}

func strFromMap(m map[string]any, key string, def string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return def
}

func floatFromMap(m map[string]any, key string, def float64) float64 {
	if v, ok := m[key].(float64); ok {
		return v
	}
	return def
}

func parseStringList(m map[string]any, key string) []string {
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	var result []string
	for _, r := range raw {
		if s, ok := r.(string); ok {
			result = append(result, s)
		}
	}
	return result
}

// ── Seed data conversion ────────────────────────────────────────────

func SeedCharactersFromData(data *NovelSeedData) []knowledge.Write {
	var writes []knowledge.Write
	for _, c := range data.Characters {
		name := strFromMap(c, "name", "")
		if name == "" {
			continue
		}
		role := strFromMap(c, "role", "")

		rawKF, _ := c["known_facts"].([]any)
		rawSec, _ := c["secrets"].([]any)

		knownFacts := make([]string, 0, len(rawKF))
		for _, kf := range rawKF {
			if s, ok := kf.(string); ok {
				knownFacts = append(knownFacts, s)
			}
		}
		secrets := make([]string, 0, len(rawSec))
		for _, s := range rawSec {
			if ss, ok := s.(string); ok {
				secrets = append(secrets, ss)
			}
		}

		ch := Character{
			Name:              name,
			Role:              role,
			Beliefs:           parseBeliefs(c),
			Goals:             parseStringList(c, "goals"),
			LastActiveChapter: 0,
			KnownFacts:        knownFacts,
			Secrets:           secrets,
		}
		writes = append(writes, NewCharacter(ch))
	}
	return writes
}

func parseBeliefs(m map[string]any) []Belief {
	raw, ok := m["beliefs"].([]any)
	if !ok {
		return nil
	}
	var result []Belief
	for _, r := range raw {
		b, ok := r.(map[string]any)
		if !ok {
			continue
		}
		result = append(result, Belief{
			Statement: strFromMap(b, "statement", ""),
			Strength:  floatFromMap(b, "strength", 0.8),
		})
	}
	return result
}

func SeedPlotThreadsFromData(data *NovelSeedData) []knowledge.Write {
	var writes []knowledge.Write
	for _, pt := range data.PlotThreads {
		thread := PlotThread{
			Title:             strFromMap(pt, "title", ""),
			Description:       strFromMap(pt, "description", ""),
			Status:            strFromMap(pt, "status", "active"),
			IntroducedChapter: intFromMap(pt, "introduced_chapter", 1),
			ResolvedChapter:   intFromMap(pt, "resolved_chapter", 0),
		}
		writes = append(writes, NewPlotThread(thread))
	}
	return writes
}

func SeedObjectsFromData(data *NovelSeedData) []knowledge.Write {
	var writes []knowledge.Write
	for _, o := range data.Objects {
		obj := Object{
			Name:                 strFromMap(o, "name", ""),
			Description:          strFromMap(o, "description", ""),
			TrajectoryType:       strFromMap(o, "trajectory_type", ""),
			CurrentHolder:        strFromMap(o, "current_holder", ""),
			FirstAppearedChapter: intFromMap(o, "first_appeared_chapter", 1),
			LastSeenChapter:      intFromMap(o, "last_seen_chapter", 0),
			Status:               strFromMap(o, "status", "active"),
			Significance:         strFromMap(o, "significance", ""),
		}
		writes = append(writes, NewObject(obj))
	}
	return writes
}

func SeedForeshadowingFromData(data *NovelSeedData) []knowledge.Write {
	var writes []knowledge.Write
	for _, f := range data.Foreshadowing {
		item := Foreshadowing{
			Description:    strFromMap(f, "description", ""),
			PlantedChapter: intFromMap(f, "planted_chapter", 1),
			PayoffChapter:  intFromMap(f, "payoff_chapter", 0),
			Status:         strFromMap(f, "status", "planted"),
		}
		writes = append(writes, NewForeshadowing(item))
	}
	return writes
}

func SeedNarrativeGoalsFromData(data *NovelSeedData) []knowledge.Write {
	var writes []knowledge.Write
	for _, g := range data.NarrativeGoals {
		goal := NarrativeGoal{
			Title:             strFromMap(g, "title", ""),
			Description:       strFromMap(g, "description", ""),
			TargetWindowStart: intFromMap(g, "target_window_start", 1),
			TargetWindowEnd:   intFromMap(g, "target_window_end", 25),
			DriftStatus:       strFromMap(g, "drift_status", "on_track"),
			DriftDetail:       strFromMap(g, "drift_detail", ""),
		}
		writes = append(writes, NewNarrativeGoal(goal))
	}
	return writes
}

func SeedMetaBeliefsFromData(data *NovelSeedData) []knowledge.Write {
	var writes []knowledge.Write
	for _, mb := range data.MetaBeliefs {
		charA := strFromMap(mb, "character_a", "")
		charB := strFromMap(mb, "character_b", "")
		if charA == "" || charB == "" {
			continue
		}
		pair := CharacterPair{CharacterA: charA, CharacterB: charB}
		writes = append(writes, NewCharacterPair(pair))
	}
	return writes
}

func SeedWorldFactsFromData(data *NovelSeedData) []knowledge.Write {
	var writes []knowledge.Write
	for _, wf := range data.WorldFacts {
		statement := strFromMap(wf, "statement", "")
		if statement == "" {
			continue
		}
		fact := WorldFact{
			Statement:       statement,
			Category:        strFromMap(wf, "category", "地点"),
			KnownBy:         parseStringList(wf, "known_by"),
			RevealedChapter: intFromMap(wf, "revealed_chapter", 1),
		}
		writes = append(writes, NewWorldFact(fact))
	}
	return writes
}

// ── Loading prose_style.json ───────────────────────────────────────────────

// LoadProseStyle loads prose_style.json from dataDir.
// Directory layout (tried in order):
//   - v2 (packs): <dataDir>/packs/novel/prose_style.json
//   - v1 (flat):  <dataDir>/prose_style.json
//
// Absence is non-fatal: returns nil without error.
func LoadProseStyle(dataDir string) *NovelProseStyle {
	if dataDir == "" {
		return nil
	}
	path := resolvePath(dataDir, "prose_style.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		fmt.Fprintf(os.Stderr, "\u26a0 prose_style.json read error at %s: %v\n", path, err)
		return nil
	}
	var style NovelProseStyle
	if err := json.Unmarshal(data, &style); err != nil {
		fmt.Fprintf(os.Stderr, "\u26a0 prose_style.json unmarshal error at %s: %v\n", path, err)
		return nil
	}
	if style.ChapterForbidden == nil {
		style.ChapterForbidden = make(map[string][]string)
	}
	if style.CharacterVoices == nil {
		style.CharacterVoices = make(map[string]ProseCharacterVoice)
	}
	return &style
}

// ── Loading quality_contract.json ──────────────────────────────────────────

// LoadQualityContract loads quality_contract.json from dataDir.
// Directory layout (tried in order):
//   - v2 (quality dir): <dataDir>/quality/quality_contract.json
//   - v1 (flat):        <dataDir>/quality_contract.json
//
// Absence is non-fatal: returns nil without error.
func LoadQualityContract(dataDir string) *NovelQualityContract {
	if dataDir == "" {
		return nil
	}
	// Try v2 (quality/ subdirectory) first
	v2Path := filepath.Join(dataDir, "quality", "quality_contract.json")
	if data, err := os.ReadFile(v2Path); err == nil {
		contract, err := parseQualityContract(data)
		if err != nil {
			fmt.Fprintf(os.Stderr, "\u26a0 quality_contract.json (v2) parse error at %s: %v\n", v2Path, err)
			return nil
		}
		return contract
	}
	// Fall back to v1 (flat)
	v1Path := filepath.Join(dataDir, "quality_contract.json")
	data, err := os.ReadFile(v1Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		fmt.Fprintf(os.Stderr, "\u26a0 quality_contract.json read error at %s: %v\n", v1Path, err)
		return nil
	}
	contract, err := parseQualityContract(data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\u26a0 quality_contract.json (v1) parse error at %s: %v\n", v1Path, err)
		return nil
	}
	return contract
}

func parseQualityContract(data []byte) (*NovelQualityContract, error) {
	var contract NovelQualityContract
	if err := json.Unmarshal(data, &contract); err != nil {
		return nil, err
	}
	if contract.Rules == nil {
		contract.Rules = []NovelQualityContractRule{}
	}
	if contract.LegacyContracts == nil {
		contract.LegacyContracts = make(map[string]any)
	}
	return &contract, nil
}

// ── Loading promise_plan.json ──────────────────────────────────────────────

// LoadPromisePlan loads promise_plan.json from dataDir.
// Directory layout (tried in order):
//   - v2 (packs): <dataDir>/packs/novel/promise_plan.json
//   - v1 (flat):  <dataDir>/promise_plan.json
//
// Absence is non-fatal: returns nil without error.
func LoadPromisePlan(dataDir string) *NovelPromisePlan {
	if dataDir == "" {
		return nil
	}
	path := resolvePath(dataDir, "promise_plan.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		fmt.Fprintf(os.Stderr, "\u26a0 promise_plan.json read error at %s: %v\n", path, err)
		return nil
	}
	var plan NovelPromisePlan
	if err := json.Unmarshal(data, &plan); err != nil {
		fmt.Fprintf(os.Stderr, "\u26a0 promise_plan.json unmarshal error at %s: %v\n", path, err)
		return nil
	}
	if plan.Promises == nil {
		plan.Promises = []NovelPromise{}
	}
	if plan.ForceArcs == nil {
		plan.ForceArcs = []NovelForceArc{}
	}
	return &plan
}

// ── Loading constraints.json ────────────────────────────────────────

// NovelConstraintItem is a single constraint from compiled constraints.json.
type NovelConstraintItem struct {
	ConstraintID     string      `json:"constraint_id"`
	Source           string      `json:"source"`
	Priority         string      `json:"priority"`
	Description      string      `json:"description"`
	Category         string      `json:"category"`
	TargetCharacter  interface{} `json:"target_character,omitempty"`
}

// LoadConstraints loads constraints.json from dataDir.
func LoadConstraints(dataDir string) []NovelConstraintItem {
	if dataDir == "" {
		return nil
	}
	path := filepath.Join(dataDir, "constraints.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "⚠ constraints.json read error at %s: %v\n", path, err)
		}
		return nil
	}
	var items []NovelConstraintItem
	if err := json.Unmarshal(data, &items); err != nil {
		fmt.Fprintf(os.Stderr, "⚠ constraints.json unmarshal error at %s: %v\n", path, err)
		return nil
	}
	if items == nil {
		items = []NovelConstraintItem{}
	}
	return items
}

// ── Loading symbol_arc.json ─────────────────────────────────────────

// SymbolArcEntry is a single entry in a symbol's arc.
type SymbolArcEntry struct {
	Chapter   int     `json:"chapter"`
	Intensity float64 `json:"intensity"`
	Meaning   string  `json:"meaning"`
}

// SymbolArc is a single symbol's arc across chapters.
type SymbolArc struct {
	SymbolID        string           `json:"symbol_id"`
	Name            string           `json:"name"`
	FirstAppearance int              `json:"first_appearance"`
	Arc             []SymbolArcEntry `json:"arc"`
}

// LoadSymbolArcs loads symbol_arc.json from dataDir/packs/novel/.
func LoadSymbolArcs(dataDir string) []SymbolArc {
	if dataDir == "" {
		return nil
	}
	path := filepath.Join(dataDir, "packs", "novel", "symbol_arc.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "⚠ symbol_arc.json read error at %s: %v\n", path, err)
		}
		return nil
	}
	var arcs []SymbolArc
	if err := json.Unmarshal(data, &arcs); err != nil {
		fmt.Fprintf(os.Stderr, "⚠ symbol_arc.json unmarshal error at %s: %v\n", path, err)
		return nil
	}
	return arcs
}

// ── Loading scent_arc.json ──────────────────────────────────────────

// ScentArcEntry is a single scent event in the per-chapter scent arc.
type ScentArcEntry struct {
	Chapter            int     `json:"chapter"`
	SongWanLevel       float64 `json:"song_wan_level"`
	JiangCiLevel       float64 `json:"jiang_ci_level"`
	EmotionalIntensity float64 `json:"emotional_intensity"`
	EventType          string  `json:"event_type"`
	TypeDetail         string  `json:"type_detail"`
}

// LoadScentArc loads scent_arc.json from dataDir/packs/novel/.
func LoadScentArc(dataDir string) []ScentArcEntry {
	if dataDir == "" {
		return nil
	}
	path := filepath.Join(dataDir, "packs", "novel", "scent_arc.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "⚠ scent_arc.json read error at %s: %v\n", path, err)
		}
		return nil
	}
	var events []ScentArcEntry
	if err := json.Unmarshal(data, &events); err != nil {
		fmt.Fprintf(os.Stderr, "⚠ scent_arc.json unmarshal error at %s: %v\n", path, err)
		return nil
	}
	return events
}

// ── Loading calendar_context.json ───────────────────────────────────

// CalendarContextEntry is per-chapter calendar info.
type CalendarContextEntry struct {
	Chapter    int    `json:"chapter"`
	Year       int    `json:"year"`
	Season     string `json:"season"`
	SongWanAge int    `json:"song_wan_age"`
	JiangCiAge int    `json:"jiang_ci_age"`
}

// LoadCalendarContext loads calendar_context.json from dataDir/packs/novel/.
func LoadCalendarContext(dataDir string) []CalendarContextEntry {
	if dataDir == "" {
		return nil
	}
	path := filepath.Join(dataDir, "packs", "novel", "calendar_context.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "⚠ calendar_context.json read error at %s: %v\n", path, err)
		}
		return nil
	}
	var entries []CalendarContextEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		fmt.Fprintf(os.Stderr, "⚠ calendar_context.json unmarshal error at %s: %v\n", path, err)
		return nil
	}
	return entries
}

// ── World seed sub-loaders ─────────────────────────────────────────

// WorldSeedEconomyEntry is a single economy snapshot from economy_seed.json.
type WorldSeedEconomyEntry struct {
	Household      string  `json:"household"`
	Income         string  `json:"income"`
	Burden         string  `json:"burden"`
	DebtLevel      string  `json:"debt_level"`
	DrugCostRatio  string  `json:"drug_cost_ratio"`
	Stress         string  `json:"stress"`
	TickRangeStart int     `json:"tick_range,omitempty"`
	TickRangeEnd   int     `json:"tick_range_end,omitempty"`
}

// LoadWorldSeedEconomy loads economy_seed.json from dataDir/world_seed/.
func LoadWorldSeedEconomy(dataDir string) []map[string]any {
	if dataDir == "" {
		return nil
	}
	path := filepath.Join(dataDir, "world_seed", "economy_seed.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var entries []map[string]any
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil
	}
	return entries
}

// WorldSeedHealthEntry is a single health snapshot from health_seed.json.
type WorldSeedHealthEntry struct {
	Tick        int      `json:"tick"`
	CharacterID string   `json:"character_id"`
	Phase       string   `json:"phase"`
	Medication  string   `json:"medication"`
	Energy      string   `json:"energy"`
	Symptoms    string   `json:"symptoms"`
	Forbidden   []string `json:"forbidden,omitempty"`
}

// LoadWorldSeedHealth loads health_seed.json from dataDir/world_seed/.
func LoadWorldSeedHealth(dataDir string) []WorldSeedHealthEntry {
	if dataDir == "" {
		return nil
	}
	path := filepath.Join(dataDir, "world_seed", "health_seed.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var entries []WorldSeedHealthEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil
	}
	return entries
}

// ── Quality contract rule mapping ──────────────────────────────────

var contractRuleMapping = []struct {
	Matcher func(validatorName string, details map[string]interface{}, message string) []string
	RuleIDs []string
}{}

func BuildContractSearchText(message string, details map[string]interface{}) string {
	if details == nil {
		return message
	}
	var parts []string
	parts = append(parts, message)
	for _, key := range []string{"issues", "violations", "warnings"} {
		if values, ok := stringSliceDetail(details[key]); ok {
			parts = append(parts, values...)
		}
	}
	return strings.Join(parts, " ")
}

// MapValidatorToContractRules maps a failed validator to quality contract rule IDs.
// Returns nil when no mapping is found.
func MapValidatorToContractRules(validatorName string, details map[string]interface{}, message string) []string {
	searchText := BuildContractSearchText(message, details)
	seen := make(map[string]bool)
	var allIDs []string

	addRule := func(ids ...string) {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				allIDs = append(allIDs, id)
			}
		}
	}

	switch validatorName {
	case "structural_compliance":
		// Collect ALL matching rules
		if strings.Contains(searchText, "MustHitBeats") || strings.Contains(searchText, "KeyDetails") || strings.Contains(searchText, "detail coverage") {
			addRule("novel_key_details_coverage")
		}
		if strings.Contains(searchText, "forbidden move") || strings.Contains(searchText, "forbidden") {
			addRule("novel_constraint_compliance")
		}
		// Ch identity drift also relates to key details
		if strings.Contains(searchText, "identity") || strings.Contains(searchText, "mismatch") || strings.Contains(searchText, "Chapter") {
			addRule("novel_key_details_coverage")
		}
	case "beat_type":
		addRule("novel_beat_alignment")
	case "world_engine_epistemic":
		addRule("world_epistemic_no_leak")
	case "causal_chain":
		addRule("world_state_consistency")
	case "world_rules_compliance":
		if strings.Contains(searchText, "epistemic") || strings.Contains(searchText, "cognitive") || strings.Contains(searchText, "knowledge") || strings.Contains(searchText, "forbidden fact") || strings.Contains(searchText, "forbidden knowledge") {
			addRule("world_epistemic_no_leak")
		}
		if strings.Contains(searchText, "consistency") || strings.Contains(searchText, "contradiction") || strings.Contains(searchText, "timeline") || strings.Contains(searchText, "location") {
			addRule("world_state_consistency", "world_object_single_location", "world_timeline_monotonic")
		}
		if len(allIDs) == 0 {
			addRule("world_epistemic_no_leak", "world_state_consistency", "world_timeline_monotonic")
		}
	}
	return allIDs
}

// BuildContractViolationFeedback generates a contract violation string for retry feedback.
func BuildContractViolationFeedback(output quality.ValidationOutput) string {
	if output.Details == nil {
		return ""
	}
	ruleIDs := extractStringSlice(output.Details, "contract_rule_ids")
	if len(ruleIDs) == 0 {
		return ""
	}

	// Build description-rich feedback
	var b strings.Builder
	if rawRules, ok := output.Details["contract_rules"].([]map[string]interface{}); ok {
		for _, r := range rawRules {
			ruleID, _ := r["rule_id"].(string)
			desc, _ := r["description"].(string)
			if ruleID != "" && desc != "" {
				if b.Len() > 0 {
					b.WriteString("\n")
				}
				b.WriteString(fmt.Sprintf("违反契约：%s - %s", ruleID, desc))
			}
		}
	} else if rawRules, ok := output.Details["contract_rules"].([]interface{}); ok {
		for _, r := range rawRules {
			if rmap, ok := r.(map[string]interface{}); ok {
				ruleID, _ := rmap["rule_id"].(string)
				desc, _ := rmap["description"].(string)
				if ruleID != "" && desc != "" {
					if b.Len() > 0 {
						b.WriteString("\n")
					}
					b.WriteString(fmt.Sprintf("违反契约：%s - %s", ruleID, desc))
				}
			}
		}
	}

	// Fallback to rule IDs only
	if b.Len() == 0 {
		for _, rid := range ruleIDs {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(fmt.Sprintf("违反契约：%s", rid))
		}
	}
	return b.String()
}

func extractStringSlice(details map[string]interface{}, key string) []string {
	if details == nil {
		return nil
	}
	if ids, ok := details[key].([]string); ok {
		return ids
	}
	if raw, ok := details[key].([]interface{}); ok {
		result := make([]string, 0, len(raw))
		for _, r := range raw {
			if s, ok := r.(string); ok {
				result = append(result, s)
			}
		}
		return result
	}
	return nil
}

// contractAwareValidator wraps a quality.Validator with quality contract context.
type contractAwareValidator struct {
	inner quality.Validator
	p     *Plugin
}

func (v *contractAwareValidator) Name() string { return v.inner.Name() }

func (v *contractAwareValidator) Validate(ctx context.Context, input quality.ValidationInput) (quality.ValidationOutput, error) {
	out, err := v.inner.Validate(ctx, input)
	if err != nil || out.Passed || v.p.qualityContract == nil {
		return out, err
	}
	v.p.EnhanceValidationOutputWithContractRules(v.Name(), &out)
	return out, nil
}

// ── Plugin methods (loaded from loader.go for package coherence) ──

// mappedContractRuleIDsForCurrentImplementation returns the set of contract rule_ids
// that have at least one static mapping entry in contractRuleMapping.
func mappedContractRuleIDsForCurrentImplementation() map[string]bool {
	return map[string]bool{
		"novel_key_details_coverage":   true,
		"novel_constraint_compliance":  true,
		"novel_beat_alignment":         true,
		"world_epistemic_no_leak":      true,
		"world_state_consistency":      true,
		"world_object_single_location": true,
		"world_timeline_monotonic":     true,
	}
}

// BuildQualityContractSummary builds a summary of quality contract state.
func (p *Plugin) BuildQualityContractSummary(results []quality.ValidationOutput) *QualityContractSummary {
	if p.qualityContract == nil {
		return &QualityContractSummary{Loaded: false}
	}

	summary := &QualityContractSummary{
		Loaded:        true,
		SchemaVersion: p.qualityContract.SchemaVersion,
		RuleCount:     len(p.qualityContract.Rules),
	}

	// Collect all rule IDs in the contract
	allRuleIDs := make(map[string]bool)
	for _, rule := range p.qualityContract.Rules {
		allRuleIDs[rule.RuleID] = true
	}

	// MappedFailureCount: count of unique contract_rule_ids seen in failures
	mappedIDs := make(map[string]bool)
	for _, result := range results {
		if result.Passed || result.Details == nil {
			continue
		}
		ids := extractStringSlice(result.Details, "contract_rule_ids")
		for _, id := range ids {
			mappedIDs[id] = true
		}
	}
	summary.MappedFailureCount = len(mappedIDs)

	// UnmappedRules: static coverage gap — contract rule_ids without a mapping entry
	mappedForCurrentImpl := mappedContractRuleIDsForCurrentImplementation()
	unmappedSeen := make(map[string]bool)
	var unmappedRules []string
	for rid := range allRuleIDs {
		if mappedForCurrentImpl[rid] {
			continue
		}
		label := rid
		if rid == "novel_promise_status" {
			label = rid + " (reporting only)"
		}
		if !unmappedSeen[label] {
			unmappedSeen[label] = true
			unmappedRules = append(unmappedRules, label)
		}
	}
	summary.UnmappedRules = unmappedRules

	return summary
}

// BuildPromisePlanSummary builds a summary of promise plan state.
func (p *Plugin) BuildPromisePlanSummary() *PromisePlanSummary {
	if p.promisePlan == nil {
		return &PromisePlanSummary{Loaded: false}
	}
	plan := p.promisePlan
	highCount := 0
	for _, pr := range plan.Promises {
		if pr.Weight >= 0.8 {
			highCount++
		}
	}
	return &PromisePlanSummary{
		Loaded:                 true,
		PromiseCount:           len(plan.Promises),
		ForceArcCount:          len(plan.ForceArcs),
		HighWeightPromiseCount: highCount,
	}
}

// EnhanceValidationOutputWithContractRules attaches contract rule context to output.
func (p *Plugin) EnhanceValidationOutputWithContractRules(vName string, output *quality.ValidationOutput) {
	if output == nil || output.Passed || p.qualityContract == nil {
		return
	}
	ruleIDs := MapValidatorToContractRules(vName, output.Details, output.Message)
	if len(ruleIDs) == 0 {
		return
	}
	if output.Details == nil {
		output.Details = make(map[string]interface{})
	}
	output.Details["contract_rule_ids"] = ruleIDs
	output.Details["quality_contract_schema_version"] = p.qualityContract.SchemaVersion

	var matchedRules []map[string]interface{}
	for _, rid := range ruleIDs {
		for _, rule := range p.qualityContract.Rules {
			if rule.RuleID == rid {
				matchedRules = append(matchedRules, map[string]interface{}{
					"rule_id":     rule.RuleID,
					"description": rule.Description,
					"severity":    rule.Severity,
					"legacy_ref":  rule.LegacyRef,
					"source":      rule.Source,
				})
				break
			}
		}
	}
	if len(matchedRules) > 0 {
		output.Details["contract_rules"] = matchedRules
	}
}

func buildChapterHardRulesSection(chapterNum int) string {
	if chapterNum <= 0 {
		return ""
	}
	var b strings.Builder
	hasContent := false

	// Boundary warning (shown for all chapters with warnings)
	if boundary := chapterBoundaryWarning(chapterNum); boundary != "" {
		hasContent = true
		b.WriteString(boundary)
	}

	// Per-chapter anchor rules
	if rules := chapterAnchorRules(chapterNum); len(rules) > 0 {
		hasContent = true
		b.WriteString(fmt.Sprintf("\n=== 本章硬规则（锚点）===\n"))
		for _, rule := range rules {
			if len(rule.MustContain) > 0 {
				b.WriteString("- 至少命中一个锚点词：")
				b.WriteString(strings.Join(rule.MustContain, " / "))
				b.WriteString("\n")
			}
			if len(rule.Forbidden) > 0 {
				b.WriteString("- 绝对禁止出现：")
				b.WriteString(strings.Join(rule.Forbidden, " / "))
				b.WriteString("\n")
			}
		}
	}

	// Per-chapter relation rules
	if relRules := chapterRelationRules(chapterNum); len(relRules) > 0 {
		hasContent = true
		b.WriteString("\n=== 本章硬规则（关系/动作）===\n")
		for _, rule := range relRules {
			if len(rule.MustNot) > 0 {
				b.WriteString("- 绝对禁止出现：")
				b.WriteString(strings.Join(rule.MustNot, " / "))
				b.WriteString("\n")
			}
			if len(rule.Skeleton) > 0 {
				b.WriteString("- 必须覆盖动作骨架：\n")
				for _, step := range rule.Skeleton {
					if step.Actor != "" {
						b.WriteString(fmt.Sprintf("  * %s：%s（关键词至少命中 %s 之一）\n",
							step.Actor, step.Note, strings.Join(step.AnyOf, " / ")))
					} else {
						b.WriteString(fmt.Sprintf("  * %s（关键词至少命中 %s 之一）\n",
							step.Note, strings.Join(step.AnyOf, " / ")))
					}
				}
			}
		}
	}

	// Per-chapter boundary warning (e.g. ch06 must not drift)
	if boundary := chapterBoundaryWarning(chapterNum); boundary != "" {
		hasContent = true
		b.WriteString(boundary)
	}

	if !hasContent {
		return ""
	}
	b.WriteString("- 上述硬规则高于风格发挥；若冲突，优先满足硬规则。\n")
	return b.String()
}

// ── Chapter hard rule helpers ──

type anchorRule struct {
	MustContain []string
	Forbidden   []string
}

type relationRule struct {
	MustNot  []string
	Skeleton []actionStep
}

type actionStep struct {
	Actor string
	Note  string
	AnyOf []string
}

func chapterAnchorRules(chapterNum int) []anchorRule {
	switch chapterNum {
	case 3:
		return []anchorRule{{
			MustContain: []string{"砂锅", "中药", "耳机"},
		}}
	case 6:
		return []anchorRule{{
			MustContain: []string{"信", "白色信封", "等我病好了"},
			Forbidden:   []string{"高一", "分班", "三班", "七班", "宿舍", "食堂", "南京", "结婚", "米兰"},
		}}
	case 8:
		return []anchorRule{{
			MustContain: []string{"八百米", "我跑完了", "听到了", "关窗"},
			Forbidden:   []string{"她也就没有理由了", "他会学着放弃你"},
		}}
	default:
		return nil
	}
}

func chapterRelationRules(chapterNum int) []relationRule {
	switch chapterNum {
	case 1:
		return []relationRule{{
			MustNot: []string{"多年以后", "命运的暗示", "注定"},
		}}
	case 2:
		return []relationRule{{
			MustNot: []string{"他喜欢她", "她在等他"},
			Skeleton: []actionStep{
				{Actor: "宋晚", Note: "走宝塔路", AnyOf: []string{"宝塔路", "七点二十", "出门"}},
			},
		}}
	case 8:
		return []relationRule{{
			MustNot: []string{"禁止写隔着好几米闻到她身上的药味"},
			Skeleton: []actionStep{
				{Actor: "宋晚", Note: "跑八百米", AnyOf: []string{"八百米", "六百米", "喘不上气"}},
				{Actor: "江辞", Note: "说听到了", AnyOf: []string{"听到了", "关窗"}},
			},
		}}
	default:
		return nil
	}
}

func chapterBoundaryWarning(chapterNum int) string {
	switch chapterNum {
	case 3:
		return ""
	case 6:
		return "- 章节边界：本章仍是初中毕业当下，不得跳到高一分班、七班、宿舍、宿舍楼、食堂等第7章语义区。\n"
	default:
		return ""
	}
}
