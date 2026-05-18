package novel

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/knowledge"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/quality"
)

const PluginID = "example.novel-writer"

const (
	DefaultBatchCount    = 100
	DefaultWordsPerBatch = 10000
	DefaultTotalWords    = DefaultBatchCount * DefaultWordsPerBatch
)

// Legacy aliases for backward compatibility.
const (
	BatchCount    = DefaultBatchCount
	WordsPerBatch = DefaultWordsPerBatch
	TotalWords    = DefaultTotalWords
)

// NovelRuntime is the interface the plugin needs from the IntegratedRuntime.
type NovelRuntime interface {
	RegisterEnterHook(state string, hook fsm.Hook) error
	RegisterExitHook(state string, hook fsm.Hook) error
	RegisterTransitionHook(fromState, toState string, hook fsm.Hook) error
	RegisterValidator(v quality.Validator) error
	GetArtifactStore() artifact.Store
	CreateKnowledgeSnapshot(ctx context.Context, taskID string, writes []knowledge.Write) (*knowledge.Version, error)
	GetKnowledgeSnapshot(ctx context.Context, versionID string) (*knowledge.Snapshot, error)
	GetLatestKnowledgeVersion(ctx context.Context, taskID string) (*knowledge.Version, error)
}

// Config controls the novel plugin behavior.
type Config struct {
	BatchCount    int
	WordsPerBatch int
	Enhanced      bool
	LLM           LLM
}

// Plugin is the Odyssey novel writer plugin.
type Plugin struct {
	batchCount    int
	wordsPerBatch int
	enhanced      bool
	llm           LLM

	// Legacy state
	chapters  []string
	wordCount int

	// Enhanced state: bridge between hooks and Execute
	prompt        string
	chapterText   string
	chapterNum    int
	knowledgeVer  string
	artifactStore artifact.Store
	rt            NovelRuntime
}

func NewPlugin() *Plugin {
	p := &Plugin{
		batchCount:    DefaultBatchCount,
		wordsPerBatch: DefaultWordsPerBatch,
		llm:           NewMockLLM(),
	}
	plugins.Register(p)
	return p
}

func NewPluginWithConfig(cfg Config) *Plugin {
	if cfg.BatchCount <= 0 {
		cfg.BatchCount = DefaultBatchCount
	}
	if cfg.WordsPerBatch <= 0 {
		cfg.WordsPerBatch = DefaultWordsPerBatch
	}
	llm := cfg.LLM
	if llm == nil {
		llm = NewMockLLM()
	}
	p := &Plugin{
		batchCount:    cfg.BatchCount,
		wordsPerBatch: cfg.WordsPerBatch,
		enhanced:      cfg.Enhanced,
		llm:           llm,
	}
	plugins.Register(p)
	return p
}

func (p *Plugin) Manifest() plugins.Manifest {
	desc := fmt.Sprintf("Simulates writing a %d-word novel in %d batches", p.wordsPerBatch*p.batchCount, p.batchCount)
	if p.enhanced {
		desc = fmt.Sprintf("Writes a %d-chapter novel with knowledge layer, quality gates, and AI generation", p.batchCount)
	}
	return plugins.Manifest{
		ID:          PluginID,
		Name:        "Novel Writer",
		Version:     "0.2.0",
		Description: desc,
	}
}

func (p *Plugin) Definition() fsm.Definition {
	states := []string{"outline"}
	for i := 1; i <= p.batchCount; i++ {
		states = append(states, fmt.Sprintf("batch_%04d", i))
	}
	states = append(states, "completed")

	var transitions []fsm.Transition
	transitions = append(transitions, fsm.Transition{
		From:    "outline",
		To:      fmt.Sprintf("batch_%04d", 1),
		Trigger: "start_writing",
	})
	for i := 1; i < p.batchCount; i++ {
		transitions = append(transitions, fsm.Transition{
			From:    fmt.Sprintf("batch_%04d", i),
			To:      fmt.Sprintf("batch_%04d", i+1),
			Trigger: "continue_writing",
		})
	}
	transitions = append(transitions, fsm.Transition{
		From:    fmt.Sprintf("batch_%04d", p.batchCount),
		To:      "completed",
		Trigger: "finish",
	})

	return fsm.Definition{
		InitialState: "outline",
		States:       states,
		Transitions:  transitions,
		Version:      "0.2.0",
	}
}

func (p *Plugin) Execute(ctx context.Context, ec plugins.ExecutionContext) error {
	if ec.State == "outline" {
		time.Sleep(time.Duration(1+rand.Intn(3)) * time.Millisecond)
		return nil
	}

	if p.enhanced {
		return p.executeEnhanced(ctx, ec)
	}
	return p.executeLegacy(ctx, ec)
}

func (p *Plugin) executeLegacy(_ context.Context, ec plugins.ExecutionContext) error {
	batchWords := p.wordsPerBatch
	time.Sleep(time.Duration(1+rand.Intn(5)) * time.Millisecond)

	chapter := generateChapter(len(p.chapters)+1, batchWords)
	p.chapters = append(p.chapters, chapter)
	p.wordCount += batchWords

	if ec.Input["fail_at"] == ec.State {
		return fmt.Errorf("novel plugin failed at state %s (word count: %d)", ec.State, p.wordCount)
	}
	return nil
}

func (p *Plugin) executeEnhanced(ctx context.Context, ec plugins.ExecutionContext) error {
	prompt := p.prompt
	if prompt == "" {
		prompt = p.buildDefaultPrompt(ec.State)
	}

	text, err := p.llm.Generate(ctx, prompt)
	if err != nil {
		return fmt.Errorf("llm generate at %s: %w", ec.State, err)
	}

	p.chapterText = text
	p.chapters = append(p.chapters, text)
	p.wordCount += len(wordSplit(text))
	p.chapterNum = batchIndex(ec.State)

	if ec.Input["fail_at"] == ec.State {
		return fmt.Errorf("novel plugin failed at state %s (word count: %d)", ec.State, p.wordCount)
	}
	return nil
}

func (p *Plugin) buildDefaultPrompt(state string) string {
	n := batchIndex(state)
	return fmt.Sprintf("You are writing Chapter %d of a novel.\nWrite approximately %d words.\n", n, p.wordsPerBatch)
}

func (p *Plugin) WordCount() int      { return p.wordCount }
func (p *Plugin) ChapterCount() int   { return len(p.chapters) }
func (p *Plugin) ChapterText() string { return p.chapterText }
func (p *Plugin) IsEnhanced() bool    { return p.enhanced }

// WireUp registers novel-specific hooks and validators with the IntegratedRuntime.
func (p *Plugin) WireUp(rt NovelRuntime) error {
	if !p.enhanced {
		return nil
	}

	p.rt = rt
	p.artifactStore = rt.GetArtifactStore()

	states := p.Definition().States
	for _, state := range states {
		if state == "outline" || state == "completed" {
			continue
		}
		if err := rt.RegisterEnterHook(state, p.enterChapterHook(state)); err != nil {
			return fmt.Errorf("register enter hook for %s: %w", state, err)
		}
		if err := rt.RegisterExitHook(state, p.exitChapterHook(state)); err != nil {
			return fmt.Errorf("register exit hook for %s: %w", state, err)
		}
	}

	// Register enter hook for "completed" to process final chapter
	if err := rt.RegisterEnterHook("completed", p.completedHook()); err != nil {
		return fmt.Errorf("register completed hook: %w", err)
	}

	if err := rt.RegisterValidator(&chapterValidator{p: p}); err != nil {
		return fmt.Errorf("register chapter_output validator: %w", err)
	}

	return nil
}

// --- Validator ---

type chapterValidator struct{ p *Plugin }

func (v *chapterValidator) Name() string { return "chapter_output" }

func (v *chapterValidator) Validate(_ context.Context, input quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	words := wordSplit(text)
	wordCount := len(words)
	minWords := v.p.wordsPerBatch / 10 // relaxed: 10% of target

	if wordCount < minWords {
		return quality.ValidationOutput{
			Passed: false, Score: 30, Weight: 1.0,
			Message:  fmt.Sprintf("chapter too short: %d words (min %d)", wordCount, minWords),
			Severity: quality.Error,
		}, nil
	}

	return quality.ValidationOutput{
		Passed: true, Score: 85, Weight: 1.0,
		Message:  fmt.Sprintf("chapter valid: %d words", wordCount),
		Severity: quality.Info,
	}, nil
}

// --- Hooks ---

func (p *Plugin) enterChapterHook(state string) fsm.Hook {
	return fsm.Hook{
		Name: "novel.enter_chapter",
		Type: fsm.HookEnter,
		Execute: func(_ context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			n := batchIndex(state)
			p.chapterNum = n
			p.prompt = p.buildDefaultPrompt(state)
			p.chapterText = ""

			newCtx := mergeContext(input.PluginContext, map[string]interface{}{
				"chapter_prompt": p.prompt,
				"chapter_num":    n,
			})
			return fsm.HookOutput{Success: true, NewPluginContext: newCtx}, nil
		},
	}
}

func (p *Plugin) exitChapterHook(state string) fsm.Hook {
	return fsm.Hook{
		Name: "novel.exit_chapter",
		Type: fsm.HookExit,
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return p.processChapterOutput(ctx, input, batchIndex(state))
		},
	}
}

func (p *Plugin) completedHook() fsm.Hook {
	return fsm.Hook{
		Name: "novel.completed",
		Type: fsm.HookEnter,
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			if p.chapterText != "" {
				return p.processChapterOutput(ctx, input, p.batchCount)
			}
			return fsm.HookOutput{Success: true}, nil
		},
	}
}

func (p *Plugin) processChapterOutput(ctx context.Context, input fsm.HookInput, chapterNum int) (fsm.HookOutput, error) {
	text := p.chapterText
	if text == "" {
		return fsm.HookOutput{Success: true}, nil
	}

	wordCount := len(wordSplit(text))

	// Store chapter as artifact
	if p.artifactStore != nil {
		art := artifact.Artifact{
			ID:     p.artifactStore.NewID(),
			TaskID: input.TaskID,
			Type:   artifact.TypeDocument,
			Name:   fmt.Sprintf("chapter_%04d.txt", chapterNum),
			Path:   fmt.Sprintf("chapters/%04d.txt", chapterNum),
			SizeBytes: int64(len(text)),
			Metadata: map[string]interface{}{
				"chapter": chapterNum, "words": wordCount, "state": input.FromState,
			},
		}
		if err := p.artifactStore.Create(ctx, art); err != nil {
			return fsm.HookOutput{}, fmt.Errorf("store chapter artifact: %w", err)
		}
	}

	// Produce knowledge writes — runtime creates snapshot from these
	writes := []fsm.KnowledgeWrite{
		{
			EntityType: EntityPlotThread,
			EntityID:   fmt.Sprintf("chapter_%04d", chapterNum),
			Payload:    []byte(fmt.Sprintf(`{"chapter":%d,"words":%d,"completed":true}`, chapterNum, wordCount)),
		},
	}

	newCtx := mergeContext(input.PluginContext, map[string]interface{}{
		"last_chapter":       chapterNum,
		"last_chapter_words": wordCount,
	})

	return fsm.HookOutput{
		Success:          true,
		NewPluginContext: newCtx,
		KnowledgeWrites:  writes,
	}, nil
}

// --- Legacy chapter generation ---

func generateChapter(num, words int) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Chapter %d\n\n", num))

	paragraphs := words / 100
	sentences := []string{
		"The sky stretched endlessly above, a canvas of deepening blue.",
		"Time moved differently here, each moment stretching like warm taffy.",
		"She paused at the threshold, heart racing with anticipation.",
		"The old library held secrets that whispered through dusty shelves.",
		"Morning light filtered through the curtains, painting golden patterns.",
		"He had waited years for this moment, and now it felt surreal.",
		"The city never truly slept; it only dreamed in neon and shadow.",
		"A gentle breeze carried the scent of approaching rain.",
		"Memories flooded back, unbidden and overwhelming.",
		"The path ahead was uncertain, but the first step was clear.",
	}

	for i := 0; i < paragraphs; i++ {
		sb.WriteString(sentences[rand.Intn(len(sentences))])
		sb.WriteString(" ")
		sb.WriteString(sentences[rand.Intn(len(sentences))])
		sb.WriteString(" ")
		sb.WriteString(sentences[rand.Intn(len(sentences))])
		sb.WriteString("\n\n")
	}

	return sb.String()
}

// --- Utility funcs ---

func batchIndex(state string) int {
	var n int
	fmt.Sscanf(state, "batch_%04d", &n)
	return n
}

func wordSplit(s string) []string {
	return strings.Fields(s)
}

func mergeContext(base map[string]interface{}, add map[string]interface{}) map[string]interface{} {
	if base == nil {
		base = make(map[string]interface{})
	}
	out := make(map[string]interface{}, len(base)+len(add))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range add {
		out[k] = v
	}
	return out
}
