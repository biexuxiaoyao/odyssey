package novel

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/plugins"
)

const PluginID = "example.novel-writer"

const (
	BatchCount    = 100
	WordsPerBatch = 10000
	TotalWords    = BatchCount * WordsPerBatch
)

type Plugin struct {
	wordCount int
	chapters  []string
}

func NewPlugin() *Plugin {
	p := &Plugin{}
	plugins.Register(p)
	return p
}

func (p *Plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          PluginID,
		Name:        "Novel Writer",
		Version:     "0.1.0",
		Description: fmt.Sprintf("Simulates writing a %d-word novel in %d batches", TotalWords, BatchCount),
	}
}

func (p *Plugin) Definition() fsm.Definition {
	states := []string{"outline"}
	for i := 1; i <= BatchCount; i++ {
		states = append(states, fmt.Sprintf("batch_%04d", i))
	}
	states = append(states, "completed")

	var transitions []fsm.Transition
	transitions = append(transitions, fsm.Transition{
		From:    "outline",
		To:      "batch_0001",
		Trigger: "start_writing",
	})
	for i := 1; i < BatchCount; i++ {
		transitions = append(transitions, fsm.Transition{
			From:    fmt.Sprintf("batch_%04d", i),
			To:      fmt.Sprintf("batch_%04d", i+1),
			Trigger: "continue_writing",
		})
	}
	transitions = append(transitions, fsm.Transition{
		From:    fmt.Sprintf("batch_%04d", BatchCount),
		To:      "completed",
		Trigger: "finish",
	})

	return fsm.Definition{
		InitialState: "outline",
		States:       states,
		Transitions:  transitions,
		Version:      "0.1.0",
	}
}

func (p *Plugin) Execute(_ context.Context, ctx plugins.ExecutionContext) error {
	// Outline state is planning only, no words generated
	if ctx.State == "outline" {
		time.Sleep(time.Duration(1+rand.Intn(3)) * time.Millisecond)
		return nil
	}

	// Simulate writing a batch
	batchWords := WordsPerBatch

	// Simulate variable processing time (1-5ms per batch)
	time.Sleep(time.Duration(1+rand.Intn(5)) * time.Millisecond)

	// Generate simulated chapter content
	chapter := generateChapter(len(p.chapters)+1, batchWords)
	p.chapters = append(p.chapters, chapter)
	p.wordCount += batchWords

	// Allow injecting failures for testing
	if ctx.Input["fail_at"] == ctx.State {
		return fmt.Errorf("novel plugin failed at state %s (word count: %d)", ctx.State, p.wordCount)
	}

	return nil
}

func (p *Plugin) WordCount() int {
	return p.wordCount
}

func (p *Plugin) ChapterCount() int {
	return len(p.chapters)
}

func generateChapter(num, words int) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Chapter %d\n\n", num))

	paragraphs := words / 100 // ~100 words per paragraph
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
