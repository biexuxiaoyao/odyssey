package noveldomain

import (
	"fmt"
	"strings"
	"testing"
)

func TestReaderKnowledgePromptSectionsForKeyChapters(t *testing.T) {
	p := NewPluginWithConfig(Config{Chapters: AllChapters})

	for _, ch := range []int{11, 12, 22} {
		prompt := p.buildChapterRenderPackage(ch, "").Prompt()
		for _, marker := range []string{"=== 戏剧性反讽", "=== 读者知识曲线", "叙事提示：当前存在显著戏剧性反讽"} {
			if !strings.Contains(prompt, marker) {
				t.Fatalf("ch%02d final prompt missing %s", ch, marker)
			}
		}
	}
}

func TestReaderKnowledgeDoesNotLeakFutureFacts(t *testing.T) {
	p := NewPluginWithConfig(Config{Chapters: AllChapters})

	cases := []struct {
		chapter     int
		futureFacts []string
	}{
		{chapter: 11, futureFacts: []string{"她结婚了", "婚礼红包是江辞给的", "出轨导致离婚"}},
		{chapter: 12, futureFacts: []string{"她结婚了", "婚礼红包是江辞给的", "出轨导致离婚"}},
		{chapter: 22, futureFacts: []string{"出轨导致离婚"}},
	}

	for _, tc := range cases {
		prompt := p.buildChapterRenderPackage(tc.chapter, "").Prompt()
		for _, fact := range tc.futureFacts {
			if strings.Contains(prompt, fact) {
				t.Fatalf("ch%02d final prompt leaked future fact %q", tc.chapter, fact)
			}
		}
	}
}

func TestReaderKnownFactsRespectFirstVisibleChapter(t *testing.T) {
	for _, tc := range []struct {
		chapter int
		fact    string
		want    bool
	}{
		{chapter: 11, fact: "她跑完了八百米", want: true},
		{chapter: 11, fact: "她结婚了", want: false},
		{chapter: 22, fact: "她结婚了", want: true},
	} {
		t.Run(fmt.Sprintf("ch%02d/%s", tc.chapter, tc.fact), func(t *testing.T) {
			got := factVisibleToReaderByChapter(tc.fact, tc.chapter)
			if got != tc.want {
				t.Fatalf("factVisibleToReaderByChapter(%q, %d)=%v, want %v", tc.fact, tc.chapter, got, tc.want)
			}
		})
	}
}
