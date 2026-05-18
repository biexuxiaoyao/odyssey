package novel

import (
	"encoding/json"

	"github.com/odyssey-ai/odyssey/internal/knowledge"
)

// Entity types tracked in the knowledge layer across chapters.
const (
	EntityCharacter     = "character"
	EntityPlotThread    = "plot_thread"
	EntityForeshadowing = "foreshadowing"
	EntityNarrativeGoal = "narrative_goal"
	EntityWorldFact     = "world_fact"
)

// NovelSchema returns the knowledge schema for the novel domain.
func NovelSchema() knowledge.Schema {
	return knowledge.Schema{
		Version: "1.0",
		EntityTypes: []knowledge.EntityType{
			{
				Name: EntityCharacter,
				Fields: []knowledge.Field{
					{Name: "name", Type: "string", Required: true},
					{Name: "role", Type: "string", Required: true},
					{Name: "mood", Type: "string", Required: false},
					{Name: "beliefs", Type: "[]object", Required: false},
					{Name: "goals", Type: "[]string", Required: false},
					{Name: "last_active_chapter", Type: "int", Required: false},
					{Name: "known_facts", Type: "[]string", Required: false},
					{Name: "secrets", Type: "[]string", Required: false},
				},
				References: []knowledge.Reference{},
			},
			{
				Name: EntityPlotThread,
				Fields: []knowledge.Field{
					{Name: "title", Type: "string", Required: true},
					{Name: "description", Type: "string", Required: true},
					{Name: "status", Type: "string", Required: true},
					{Name: "introduced_chapter", Type: "int", Required: false},
					{Name: "resolved_chapter", Type: "int", Required: false},
				},
				References: []knowledge.Reference{},
			},
			{
				Name: EntityForeshadowing,
				Fields: []knowledge.Field{
					{Name: "description", Type: "string", Required: true},
					{Name: "planted_chapter", Type: "int", Required: true},
					{Name: "payoff_chapter", Type: "int", Required: false},
					{Name: "status", Type: "string", Required: true},
				},
				References: []knowledge.Reference{},
			},
			{
				Name: EntityNarrativeGoal,
				Fields: []knowledge.Field{
					{Name: "title", Type: "string", Required: true},
					{Name: "description", Type: "string", Required: true},
					{Name: "target_window_start", Type: "int", Required: false},
					{Name: "target_window_end", Type: "int", Required: false},
					{Name: "drift_status", Type: "string", Required: true},
					{Name: "drift_detail", Type: "string", Required: false},
				},
				References: []knowledge.Reference{},
			},
			{
				Name: EntityWorldFact,
				Fields: []knowledge.Field{
					{Name: "statement", Type: "string", Required: true},
					{Name: "category", Type: "string", Required: true},
					{Name: "known_by", Type: "[]string", Required: false},
					{Name: "revealed_chapter", Type: "int", Required: false},
				},
				References: []knowledge.Reference{},
			},
		},
	}
}

// --- Entity structs ---

type Character struct {
	Name              string   `json:"name"`
	Role              string   `json:"role"`
	Mood              string   `json:"mood"`
	Beliefs           []Belief `json:"beliefs"`
	Goals             []string `json:"goals"`
	LastActiveChapter int      `json:"last_active_chapter"`
	KnownFacts        []string `json:"known_facts"`
	Secrets           []string `json:"secrets"`
}

type Belief struct {
	Statement string  `json:"statement"`
	Strength  float64 `json:"strength"`
}

type PlotThread struct {
	Title              string `json:"title"`
	Description        string `json:"description"`
	Status             string `json:"status"`
	IntroducedChapter  int    `json:"introduced_chapter"`
	ResolvedChapter    int    `json:"resolved_chapter"`
}

type Foreshadowing struct {
	Description    string `json:"description"`
	PlantedChapter int    `json:"planted_chapter"`
	PayoffChapter  int    `json:"payoff_chapter"`
	Status         string `json:"status"`
}

type NarrativeGoal struct {
	Title             string `json:"title"`
	Description       string `json:"description"`
	TargetWindowStart int    `json:"target_window_start"`
	TargetWindowEnd   int    `json:"target_window_end"`
	DriftStatus       string `json:"drift_status"`
	DriftDetail       string `json:"drift_detail"`
}

type WorldFact struct {
	Statement        string   `json:"statement"`
	Category         string   `json:"category"`
	KnownBy          []string `json:"known_by"`
	RevealedChapter  int      `json:"revealed_chapter"`
}

// --- Knowledge helpers: marshal/unmarshal ---

func NewCharacter(c Character) knowledge.Write {
	payload, _ := json.Marshal(c)
	return knowledge.Write{
		EntityType: EntityCharacter,
		EntityID:   c.Name,
		Payload:    payload,
	}
}

func NewPlotThread(p PlotThread) knowledge.Write {
	payload, _ := json.Marshal(p)
	return knowledge.Write{
		EntityType: EntityPlotThread,
		EntityID:   p.Title,
		Payload:    payload,
	}
}

func NewForeshadowing(f Foreshadowing) knowledge.Write {
	payload, _ := json.Marshal(f)
	return knowledge.Write{
		EntityType: EntityForeshadowing,
		EntityID:   f.Description,
		Payload:    payload,
	}
}

func NewNarrativeGoal(g NarrativeGoal) knowledge.Write {
	payload, _ := json.Marshal(g)
	return knowledge.Write{
		EntityType: EntityNarrativeGoal,
		EntityID:   g.Title,
		Payload:    payload,
	}
}

func NewWorldFact(f WorldFact) knowledge.Write {
	payload, _ := json.Marshal(f)
	return knowledge.Write{
		EntityType: EntityWorldFact,
		EntityID:   f.Statement,
		Payload:    payload,
	}
}

func ParseCharacter(data []byte) (Character, error) {
	var c Character
	err := json.Unmarshal(data, &c)
	return c, err
}

func ParsePlotThread(data []byte) (PlotThread, error) {
	var p PlotThread
	err := json.Unmarshal(data, &p)
	return p, err
}

func ParseForeshadowing(data []byte) (Foreshadowing, error) {
	var f Foreshadowing
	err := json.Unmarshal(data, &f)
	return f, err
}

func ParseNarrativeGoal(data []byte) (NarrativeGoal, error) {
	var g NarrativeGoal
	err := json.Unmarshal(data, &g)
	return g, err
}

func ParseWorldFact(data []byte) (WorldFact, error) {
	var f WorldFact
	err := json.Unmarshal(data, &f)
	return f, err
}
