package novel

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"time"
)

// LLM defines the interface for prose generation.
type LLM interface {
	Generate(ctx context.Context, prompt string) (string, error)
}

// MockLLM generates semi-realistic chapter text from the prompt context.
// It parses character names and key details from the prompt to produce
// context-aware prose for testing the full Odyssey pipeline.
type MockLLM struct {
	seed int64
}

func NewMockLLM() *MockLLM {
	return &MockLLM{seed: time.Now().UnixNano()}
}

func (m *MockLLM) Generate(_ context.Context, prompt string) (string, error) {
	rng := rand.New(rand.NewSource(m.seed))
	m.seed++ // advance for variety across chapters

	// Extract character names from the prompt
	chars := extractNames(prompt)
	// Extract plot threads
	threads := extractPlotThreads(prompt)
	// Extract chapter number
	chapterNum := extractChapterNum(prompt)

	return m.generateChapter(rng, chars, threads, chapterNum), nil
}

func (m *MockLLM) generateChapter(rng *rand.Rand, chars []string, threads []string, chapterNum int) string {
	var sb strings.Builder

	location := pickLocation(rng)
	timeOfDay := pickTimeOfDay(rng)
	weather := pickWeather(rng)
	protagonist := "the protagonist"
	if len(chars) > 0 {
		protagonist = chars[0]
	}

	sentences := sentenceLibrary()

	sb.WriteString(fmt.Sprintf("Chapter %d\n\n", chapterNum))
	sb.WriteString(fmt.Sprintf("The %s light filtered through the windows of the %s. ", timeOfDay, location))
	sb.WriteString(fmt.Sprintf("%s had been here for what felt like hours, ", protagonist))
	sb.WriteString(fmt.Sprintf("the %s air doing little to ease the tension that had settled in their shoulders.\n\n", weather))

	// Scene setup paragraph
	sb.WriteString(buildParagraph(rng, sentences, 4))
	sb.WriteString("\n\n")

	// Character interaction paragraph
	if len(chars) > 1 {
		sb.WriteString(fmt.Sprintf("%s glanced toward %s. ", chars[0], chars[1]))
		sb.WriteString(buildParagraph(rng, sentences, 3))
		sb.WriteString("\n\n")
	}

	// Plot advancement paragraph
	if len(threads) > 0 {
		thread := threads[rng.Intn(len(threads))]
		sb.WriteString(fmt.Sprintf("The thought of %s lingered, unwelcome. ", strings.ToLower(thread)))
		sb.WriteString(buildParagraph(rng, sentences, 4))
		sb.WriteString("\n\n")
	}

	// Internal reflection
	sb.WriteString(fmt.Sprintf("%s remembered something — a fragment of the past that refused to stay buried. ", protagonist))
	sb.WriteString(buildParagraph(rng, sentences, 3))
	sb.WriteString("\n\n")

	// Ending hook
	endings := []string{
		"A sound from outside broke the silence. Something was about to change.",
		"In the corner of their eye, a shadow moved. They were not alone.",
		"The door opened, and with it came the cold certainty that nothing would be the same.",
		"For a moment, everything was still. Then the world shifted, imperceptibly but irrevocably.",
		"Somewhere in the distance, a bell tolled. It was time.",
	}
	sb.WriteString(endings[rng.Intn(len(endings))])
	sb.WriteString("\n")

	return sb.String()
}

func extractNames(prompt string) []string {
	var names []string
	seen := map[string]bool{}
	for _, line := range strings.Split(prompt, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			// Extract name before colon or first descriptive word
			content := strings.TrimPrefix(strings.TrimPrefix(line, "- "), "* ")
			if idx := strings.Index(content, ":"); idx > 0 {
				name := strings.TrimSpace(content[:idx])
				// Extract just the name part, before any parentheses
				if parenIdx := strings.Index(name, " ("); parenIdx > 0 {
					name = strings.TrimSpace(name[:parenIdx])
				}
				if !seen[name] && len(name) > 1 {
					names = append(names, name)
					seen[name] = true
				}
			}
		}
	}
	if len(names) == 0 {
		names = []string{"the traveler"}
	}
	return names
}

func extractPlotThreads(prompt string) []string {
	var threads []string
	inPlotSection := false
	for _, line := range strings.Split(prompt, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "Plot Thread") || strings.Contains(line, "Plot thread") {
			inPlotSection = true
			continue
		}
		if inPlotSection && strings.HasPrefix(line, "- ") {
			content := strings.TrimPrefix(line, "- ")
			if idx := strings.Index(content, ":"); idx > 0 {
				threads = append(threads, strings.TrimSpace(content[:idx]))
			}
		}
		if inPlotSection && line == "" {
			break
		}
	}
	if len(threads) == 0 {
		threads = []string{"an unfinished matter"}
	}
	return threads
}

func extractChapterNum(prompt string) int {
	for _, line := range strings.Split(prompt, "\n") {
		line = strings.TrimSpace(line)
		trimmed := line
		for _, prefix := range []string{"Writing Chapter ", "Chapter "} {
			if after, ok := strings.CutPrefix(trimmed, prefix); ok {
				var n int
				if _, err := fmt.Sscanf(after, "%d", &n); err == nil && n > 0 {
					return n
				}
			}
		}
	}
	return 1
}

func pickLocation(rng *rand.Rand) string {
	return []string{"tavern", "courtyard", "temple", "market", "bridge", "forest edge"}[rng.Intn(6)]
}

func pickTimeOfDay(rng *rand.Rand) string {
	return []string{"morning", "afternoon", "evening", "late night"}[rng.Intn(4)]
}

func pickWeather(rng *rand.Rand) string {
	return []string{"cool", "heavy", "damp", "still", "thin"}[rng.Intn(5)]
}

func sentenceLibrary() []string {
	return []string{
		"Nothing about this felt right, but then again, nothing had for a long time.",
		"The silence between words carried more weight than the words themselves.",
		"There were questions that could not be asked, and answers that could not be spoken.",
		"Every gesture carried the weight of years unspoken, of debts unpaid, of trusts betrayed.",
		"The past was never truly past — it lay dormant, waiting for the right moment to surface.",
		"Trust was a currency spent carefully, and some had already spent too much.",
		"In the quiet moments, the truth had a way of pressing against the edges of awareness.",
		"The world did not slow down for anyone, but sometimes a single moment could stretch into an eternity.",
		"There was a rhythm to the way things unfolded, a pattern that only became visible in hindsight.",
		"Fear was not the absence of courage. It was the proof of it.",
		"Some things, once seen, could never be unseen. Some truths, once known, could never be unknown.",
		"The line between caution and paranoia had blurred somewhere along the way.",
		"Nothing in the world was ever truly free — everything had its price, its consequence, its invisible ledger.",
		"The art of survival was not in fighting every battle, but in knowing which ones to avoid.",
		"Faces could lie. Words could deceive. But the small, unconscious gestures — those always told the truth.",
	}
}

func buildParagraph(rng *rand.Rand, sentences []string, count int) string {
	var parts []string
	for i := 0; i < count; i++ {
		parts = append(parts, sentences[rng.Intn(len(sentences))])
	}
	return strings.Join(parts, " ")
}
