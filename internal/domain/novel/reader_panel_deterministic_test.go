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

	t.Run("long prose without core objects yields object issue", func(t *testing.T) {
		prose := strings.Repeat("这是一个很长的段落，只谈论无关的事情。", 150) // >2000 runes, no objects
		summary := panel.EvaluateChapter(chapter, prose)
		assertFindingContains(t, summary, "object:")
	})

	t.Run("long prose with object mention avoids object issue", func(t *testing.T) {
		prose := strings.Repeat("这是一个很长的段落，然后突然提到了保温杯。", 150)
		summary := panel.EvaluateChapter(chapter, prose)
		for _, f := range summary.Findings {
			if strings.HasPrefix(f.Text, "object:") {
				t.Fatalf("unexpected object finding when 保温杯 present: %q", f.Text)
			}
		}
	})

	t.Run("long prose without core motif yields motif issue", func(t *testing.T) {
		prose := strings.Repeat("这是一个很长的段落，只谈论无关的事情。", 150) // >2000 runes, no motifs
		summary := panel.EvaluateChapter(chapter, prose)
		assertFindingContains(t, summary, "motif:")
	})

	t.Run("long prose with motif mention avoids motif issue", func(t *testing.T) {
		prose := strings.Repeat("这是一个很长的段落，然后提到了中药味。", 150)
		summary := panel.EvaluateChapter(chapter, prose)
		for _, f := range summary.Findings {
			if strings.HasPrefix(f.Text, "motif:") {
				t.Fatalf("unexpected motif finding when 中药味 present: %q", f.Text)
			}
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
