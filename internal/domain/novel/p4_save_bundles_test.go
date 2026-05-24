package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestP4_SavePromptBundles(t *testing.T) {
	ctx := context.Background()

	baseDir := filepath.Join("..", "..", "..", ".odyssey-data", "zhongyaowei", "chapters")
	texts, err := loadRealChapterTexts(baseDir)
	if err != nil {
		t.Fatalf("load chapters: %v", err)
	}

	p := NewPluginWithConfig(Config{
		BatchCount:   25,
		ChapterCount: 25,
		Chapters:     AllChapters,
	})
	p.LoadChaptersForQuality(texts)
	report := p.EvaluateLoadedNovelQuality(ctx)

	outDir := filepath.Join("..", "..", "..", ".odyssey-data", "zhongyaowei", "p4_revision")
	os.MkdirAll(outDir, 0755)

	// Save bundles
	for _, bundle := range report.RevisionPromptBundles {
		ch := bundle.Chapter
		var origText string
		for _, chReport := range report.Chapters {
			if chReport.Chapter == ch {
				origText = texts[ch-1]
				break
			}
		}
		data := struct {
			Order               int      `json:"order"`
			Chapter             int      `json:"chapter"`
			Title               string   `json:"title"`
			CurrentScore        float64  `json:"current_score"`
			WeakReasons         []string `json:"weak_reasons"`
			RewriteObjectives   []string `json:"rewrite_objectives"`
			AcceptanceCriteria  []string `json:"acceptance_criteria"`
			PromptText          string   `json:"prompt_text"`
			OriginalText        string   `json:"original_text"`
		}{
			Order:              bundle.Order,
			Chapter:            ch,
			Title:              bundle.Title,
			CurrentScore:       bundle.CurrentScore,
			WeakReasons:        bundle.WeakReasons,
			RewriteObjectives:  append([]string(nil), bundle.RewriteObjectives...),
			AcceptanceCriteria: append([]string(nil), bundle.AcceptanceCriteria...),
			PromptText:         bundle.PromptText,
			OriginalText:       origText,
		}
		b, _ := json.MarshalIndent(data, "", "  ")
		filename := fmt.Sprintf("ch%02d_%s_bundle.json", ch, bundle.Title)
		os.WriteFile(filepath.Join(outDir, filename), b, 0644)
		t.Logf("saved: %s", filename)
	}

	// Build summary
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# P4 修订执行 — 第一批弱章\n\n"))
	sb.WriteString(fmt.Sprintf("Overall Score: %.1f\n", report.OverallScore))
	sb.WriteString(fmt.Sprintf("Total Words: %d / %d\n", report.TotalWords, report.TargetWords))
	sb.WriteString(fmt.Sprintf("Target: 78.0 (+%.1f)\n\n", report.BaselineDiff.Deltas.OverallScore))
	sb.WriteString("## 修订顺序\n\n")
	for i, bundle := range report.RevisionPromptBundles {
		sb.WriteString(fmt.Sprintf("%d. ch%02d《%s》 score=%.1f — bundle: ch%02d_%s_bundle.json\n",
			i+1, bundle.Chapter, bundle.Title, bundle.CurrentScore, bundle.Chapter, bundle.Title))
	}
	os.WriteFile(filepath.Join(outDir, "P4_REVISION_README.md"), []byte(sb.String()), 0644)
	t.Logf("saved: P4_REVISION_README.md")
}
