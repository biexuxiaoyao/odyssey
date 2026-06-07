package noveldomain

import (
	"fmt"
	"os"
	"path/filepath"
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

func TestProseStyleInjection_Ch6ForbiddenRules(t *testing.T) {
	ps := &NovelProseStyle{
		GlobalRules: []ProseGlobalRule{
			{
				ConstraintID: "hard_ch06_letter_anti_leak",
				Description:  "第6章信背面只能极短闪现为密密小字，像药方；不得写药名、加减逻辑、体质判断或用途",
				Priority:     "critical",
			},
		},
		ChapterForbidden: map[string][]string{
			"6": {"不写药名/加减逻辑/温补", "不解释信背面含义"},
		},
		CharacterVoices: map[string]ProseCharacterVoice{},
	}
	p := NewPluginWithConfig(Config{
		Chapters:   AllChapters,
		ProseStyle: ps,
	})
	prompt := p.buildChapterRenderPackage(6, "").Prompt()

	// Check global rules description appears
	if !strings.Contains(prompt, "不得写药名、加减逻辑、体质判断或用途") {
		t.Fatal("ch06 prompt missing global rule description '不得写药名、加减逻辑、体质判断或用途'")
	}
	// Check priority tag appears
	if !strings.Contains(prompt, "[critical]") {
		t.Fatal("ch06 prompt missing priority tag '[critical]' on global rule")
	}
	// Check chapter-specific forbidden appears
	if !strings.Contains(prompt, "不解释信背面含义") {
		t.Fatal("ch06 prompt missing chapter_forbidden '不解释信背面含义'")
	}
	// Verify section header exists
	if !strings.Contains(prompt, "=== 文体规则（全局） ===") {
		t.Fatal("ch06 prompt missing ProseStyle section header")
	}
	if !strings.Contains(prompt, "=== 本章禁区 ===") {
		t.Fatal("ch06 prompt missing chapter forbidden section header")
	}
	t.Logf("✅ ch06 prose style injection: global_rules and chapter_forbidden present in prompt")
}

func TestProseStyleInjection_Ch8ForbiddenRules(t *testing.T) {
	ps := &NovelProseStyle{
		GlobalRules: []ProseGlobalRule{
			{
				ConstraintID: "hard_ch08_window_no_explanation",
				Description:  "第8章只保留'我跑完了/听到了/关窗/咔哒'动作骨架，不得解释江辞动机",
				Priority:     "critical",
			},
		},
		ChapterForbidden: map[string][]string{
			"8": {"不解释江辞动机", "禁止远距离闻味"},
		},
		CharacterVoices: map[string]ProseCharacterVoice{},
	}
	p := NewPluginWithConfig(Config{
		Chapters:   AllChapters,
		ProseStyle: ps,
	})
	prompt := p.buildChapterRenderPackage(8, "").Prompt()

	if !strings.Contains(prompt, "不得解释江辞动机") {
		t.Fatal("ch08 prompt missing global rule '不得解释江辞动机'")
	}
	if !strings.Contains(prompt, "不解释江辞动机") {
		t.Fatal("ch08 prompt missing chapter_forbidden '不解释江辞动机'")
	}
	if !strings.Contains(prompt, "禁止远距离闻味") {
		t.Fatal("ch08 prompt missing chapter_forbidden '禁止远距离闻味'")
	}
	t.Logf("✅ ch08 prose style injection: global_rules and chapter_forbidden present in prompt")
}

func TestProseStyleInjection_CharacterVoice(t *testing.T) {
	ps := &NovelProseStyle{
		GlobalRules:      []ProseGlobalRule{},
		ChapterForbidden: map[string][]string{},
		CharacterVoices: map[string]ProseCharacterVoice{
			"song_wan": {Name: "宋晚", NarrativeVoice: "full"},
		},
	}
	p := NewPluginWithConfig(Config{
		Chapters:   AllChapters,
		ProseStyle: ps,
	})
	prompt := p.buildChapterRenderPackage(1, "").Prompt()

	if !strings.Contains(prompt, "full") {
		t.Fatal("ch01 prompt missing narrative_voice for 宋晚")
	}
	if !strings.Contains(prompt, "=== POV 文体提示 ===") {
		t.Fatal("ch01 prompt missing POV voice section header")
	}
	t.Logf("✅ ch01 prose style injection: character_voice present in prompt")
}

func TestProseStyleInjection_DualPOVCharacterVoice(t *testing.T) {
	ps := &NovelProseStyle{
		GlobalRules:      []ProseGlobalRule{},
		ChapterForbidden: map[string][]string{},
		CharacterVoices: map[string]ProseCharacterVoice{
			"song_wan": {Name: "宋晚", NarrativeVoice: "full"},
			"jiang_ci": {Name: "江辞", NarrativeVoice: "minimal"},
		},
	}
	p := NewPluginWithConfig(Config{
		Chapters:   AllChapters,
		ProseStyle: ps,
	})
	// Chapter 4 has POV "宋晚+江辞"
	prompt := p.buildChapterRenderPackage(4, "").Prompt()

	if !strings.Contains(prompt, "full") {
		t.Fatal("ch04 prompt missing narrative_voice for 宋晚")
	}
	if !strings.Contains(prompt, "minimal") {
		t.Fatal("ch04 prompt missing narrative_voice for 江辞")
	}
	t.Logf("✅ ch04 prose style injection: both POV voices present in prompt")
}

func TestProseStyleInjection_MissingDegradesGracefully(t *testing.T) {
	p := NewPluginWithConfig(Config{
		Chapters: AllChapters,
	})
	prompt := p.buildChapterRenderPackage(6, "").Prompt()

	// No prose style sections should appear
	if strings.Contains(prompt, "=== 文体规则（全局） ===") {
		t.Fatal("ch06 prompt should NOT have prose style section when no prose_style is loaded")
	}
	t.Logf("✅ missing prose_style: no prose style sections in prompt")
}

func TestProseStyleInjection_ForbiddenMergedIntoConstraints(t *testing.T) {
	ps := &NovelProseStyle{
		GlobalRules: []ProseGlobalRule{},
		ChapterForbidden: map[string][]string{
			"6": {"不写药名/加减逻辑/温补"},
		},
		CharacterVoices: map[string]ProseCharacterVoice{},
	}
	p := NewPluginWithConfig(Config{
		Chapters:   AllChapters,
		ProseStyle: ps,
	})
	pkg := p.buildChapterRenderPackage(6, "")

	// Chapter_forbidden rules should be merged into constraints
	found := false
	for _, c := range pkg.Chapter.Constraints {
		if c == "不写药名/加减逻辑/温补" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("chapter_forbidden rule '不写药名/加减逻辑/温补' should be merged into Chapter.Constraints")
	}

	// Should also appear in Contract.ForbiddenMoves
	found = false
	for _, fm := range pkg.Contract.ForbiddenMoves {
		if fm == "不写药名/加减逻辑/温补" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("chapter_forbidden rule should appear in Contract.ForbiddenMoves")
	}
	t.Logf("✅ chapter_forbidden merged into constraints and Contract.ForbiddenMoves")
}

// TestProseStyleInjection_RealShape verifies the integration with a JSON
// fixture matching the real compiled prose_style.json shape.
func TestProseStyleInjection_RealShape(t *testing.T) {
	realJSON := `{
		"character_voices": {
			"song_wan": {"name": "宋晚", "narrative_voice": "full"},
			"jiang_ci": {"name": "江辞", "narrative_voice": "minimal"},
			"su_nianbei": {"name": "苏念北", "narrative_voice": "spoken"}
		},
		"global_rules": [
			{
				"constraint_id": "hard_ch06_letter_anti_leak",
				"description": "第6章信背面只能极短闪现为密密小字，像药方；不得写药名、加减逻辑、体质判断或用途",
				"priority": "critical",
				"count_check": false,
				"max_occurrences": 0,
				"pov_ban": []
			},
			{
				"constraint_id": "hard_ch08_window_no_explanation",
				"description": "第8章只保留'我跑完了/听到了/关窗/咔哒'动作骨架，不得解释江辞动机",
				"priority": "critical",
				"count_check": false,
				"max_occurrences": 0,
				"pov_ban": []
			}
		],
		"chapter_forbidden": {}
	}`

	dir := t.TempDir()
	packsDir := filepath.Join(dir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packsDir, "prose_style.json"), []byte(realJSON), 0644); err != nil {
		t.Fatal(err)
	}

	ps := LoadProseStyle(dir)
	if ps == nil {
		t.Fatal("LoadProseStyle returned nil for real-shape JSON")
	}
	if len(ps.GlobalRules) != 2 {
		t.Fatalf("expected 2 global_rules, got %d", len(ps.GlobalRules))
	}
	if !strings.Contains(ps.GlobalRules[0].Description, "不得写药名、加减逻辑") {
		t.Fatalf("global rule description missing '不得写药名、加减逻辑': %s", ps.GlobalRules[0].Description)
	}
	if ps.CharacterVoices["song_wan"].Name != "宋晚" {
		t.Fatalf("expected CharacterVoices[song_wan].Name == '宋晚', got %q", ps.CharacterVoices["song_wan"].Name)
	}
	if ps.CharacterVoices["jiang_ci"].NarrativeVoice != "minimal" {
		t.Fatalf("expected CharacterVoices[jiang_ci].NarrativeVoice == 'minimal', got %q", ps.CharacterVoices["jiang_ci"].NarrativeVoice)
	}

	// Load into plugin and verify prompt injection
	p := NewPluginWithConfig(Config{
		Chapters:     AllChapters,
		NovelDataDir: dir,
	})
	prompt := p.buildChapterRenderPackage(1, "").Prompt()
	if !strings.Contains(prompt, "=== POV 文体提示 ===") {
		t.Fatal("ch01 prompt missing POV voice section with real shape data")
	}
	if !strings.Contains(prompt, "full") {
		t.Fatal("ch01 prompt missing narrative_voice 'full' for 宋晚")
	}

	// Chapter 6: global rule about 信背面 should appear
	prompt6 := p.buildChapterRenderPackage(6, "").Prompt()
	if !strings.Contains(prompt6, "不得写药名、加减逻辑、体质判断或用途") {
		t.Fatal("ch06 prompt missing global rule description about 信背面")
	}
	if !strings.Contains(prompt6, "[critical]") {
		t.Fatal("ch06 prompt missing priority tag [critical]")
	}

	t.Logf("✅ real-shape prose_style: loaded and injected into prompt successfully")
}

func TestProseStyleInjection_RealCompiledPromptSmoke(t *testing.T) {
	compiledDir := realZhongyaoweiCompiledDir(t)
	chapters, sourceInfo := LoadChapterDefsFromDataDirOrFallback(compiledDir, AllChapters)
	if sourceInfo.Source != "v2_packs_novel" {
		t.Fatalf("expected real compiled chapters from v2 packs/novel, got %s", sourceInfo.String())
	}

	p := NewPluginWithConfig(Config{
		Chapters:     chapters,
		NovelDataDir: compiledDir,
	})

	ch6 := p.buildChapterRenderPackage(6, "").Prompt()
	for _, want := range []string{
		"=== 文体规则（全局） ===",
		"=== POV 文体提示 ===",
		"背面极短闪现：背面也有字，密密的，像药方",
		"不写任何药名、加减逻辑、体质判断或温补含义",
		"第6章信背面只能极短闪现为密密小字，像药方；不得写药名、加减逻辑、体质判断或用途",
	} {
		if !strings.Contains(ch6, want) {
			t.Fatalf("real ch06 prompt missing %q", want)
		}
	}

	ch8 := p.buildChapterRenderPackage(8, "").Prompt()
	for _, want := range []string{
		"气味判断必须来自近距离汗味、洗发水、阳光味、无杯口药味的对比",
		"禁止写隔着好几米闻到她身上的药味",
		"第8章只保留'我跑完了/听到了/关窗/咔哒'动作骨架，不得解释江辞动机",
	} {
		if !strings.Contains(ch8, want) {
			t.Fatalf("real ch08 prompt missing %q", want)
		}
	}

	t.Logf("✅ real compiled prompt smoke: %s", sourceInfo.String())
}
