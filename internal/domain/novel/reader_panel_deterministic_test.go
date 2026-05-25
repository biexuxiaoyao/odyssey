package noveldomain

import (
	"strings"
	"testing"
)

func TestDeterministicReaderPanel(t *testing.T) {
	runDeterministicReaderPanelAssertions(t)
}

func TestReaderDeterministicPanel(t *testing.T) {
	runDeterministicReaderPanelAssertions(t)
}

func runDeterministicReaderPanelAssertions(t *testing.T) {
	panel := DeterministicReaderPanel{}
	chapter := ChapterDef{Number: 1, Title: "测试章"}

	t.Run("short chapter yields pacing issue", func(t *testing.T) {
		summary := panel.EvaluateChapter(chapter, "她站在雨里，想起那一年的中药味。")
		assertFindingContains(t, summary, "pacing:")
	})

	t.Run("dialogue heavy prose yields voice issue", func(t *testing.T) {
		prose := "旁白。" + strings.Repeat("“我们还是别说了。”", 20)
		summary := panel.EvaluateChapter(chapter, prose)
		assertFindingContains(t, summary, "voice: 对话偏多")
	})

	t.Run("empty prose yields no findings", func(t *testing.T) {
		summary := panel.EvaluateChapter(chapter, "")
		if len(summary.Findings) != 0 {
			t.Fatalf("expected empty findings for empty prose, got %d", len(summary.Findings))
		}
	})
}

func assertFindingContains(t *testing.T, summary ReaderSignalSummary, want string) {
	t.Helper()
	for _, finding := range summary.Findings {
		if strings.Contains(finding.Text, want) {
			return
		}
	}
	t.Fatalf("expected finding containing %q, got %#v", want, summary.Findings)
}
