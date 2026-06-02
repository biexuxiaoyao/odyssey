package noveldomain

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/odyssey-ai/odyssey/internal/knowledge"
)

// NovelSeedData holds all 7 seed sections loaded from character_seed.json.
type NovelSeedData struct {
	Characters      []map[string]any `json:"characters"`
	PlotThreads     []map[string]any `json:"plot_threads"`
	Objects         []map[string]any `json:"objects"`
	Foreshadowing   []map[string]any `json:"foreshadowing"`
	NarrativeGoals  []map[string]any `json:"narrative_goals"`
	MetaBeliefs     []map[string]any `json:"meta_beliefs"`
	WorldFacts      []map[string]any `json:"world_facts"`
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
