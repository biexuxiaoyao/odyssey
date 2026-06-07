package noveldomain

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

func TestChapterAnchorConflictValidator_Ch06CatchesCollege(t *testing.T) {
	p := &Plugin{chapterNum: 6}
	v := &chapterAnchorConflictValidator{p: p}

	badText := "毕业典礼后，她回到大学宿舍收拾行李。住了四年，学士帽放在桌上。"
	p.chapterText = badText
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Errorf("ch06 with '大学/宿舍/学士帽' should fail")
	}
	if result.Severity != quality.Critical {
		t.Errorf("ch06 should be Critical, got %v", result.Severity)
	}

	goodText := "毕业典礼后，宋晚回到教室收拾抽屉，发现一个白色信封。"
	p.chapterText = goodText
	result, _ = v.Validate(context.Background(), quality.ValidationInput{})
	if !result.Passed {
		t.Errorf("ch06 with correct anchor should pass, got fail: %v", result.Details["issues"])
	}
}

func TestRelationshipStateValidator_Ch08CatchesExplanatoryNarration(t *testing.T) {
	p := &Plugin{chapterNum: 8}
	v := &relationshipStateValidator{p: p}

	badText := "她跑完了八百米。她想找个人说。第一个想到的是江辞。"
	p.chapterText = badText
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Errorf("ch08 with '她想找个人说' should fail")
	}
	if result.Severity != quality.Critical {
		t.Errorf("ch08 should be Critical, got %v", result.Severity)
	}

	goodText := "她跑完了八百米。第一个想到的是江辞。她跑到七班教室门口。"
	p.chapterText = goodText
	result, _ = v.Validate(context.Background(), quality.ValidationInput{})
	if !result.Passed {
		t.Errorf("ch08 correct text should pass")
	}
}

func TestRelationshipStateValidator_Ch02CatchesAdjacentClass(t *testing.T) {
	p := &Plugin{chapterNum: 2}
	v := &relationshipStateValidator{p: p}

	badText := "隔壁班的那个男生，叫江辞。"
	p.chapterText = badText
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Errorf("ch02 with '隔壁班' should fail")
	}
	if result.Severity != quality.Critical {
		t.Errorf("ch02 should be Critical, got %v", result.Severity)
	}

	goodText := "班上那个男生，叫江辞。下雨了，江辞把伞递给她，自己走进雨里。他的书包湿了。"
	p.chapterText = goodText
	result, _ = v.Validate(context.Background(), quality.ValidationInput{})
	if !result.Passed {
		t.Errorf("ch02 with '班上' should pass")
	}
}

func TestRelationshipStateValidator_Ch16BansJiangCi(t *testing.T) {
	p := &Plugin{chapterNum: 16}
	v := &relationshipStateValidator{p: p}

	badText := "她路过中药房。江辞站在门口。"
	p.chapterText = badText
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Errorf("ch16 with '江辞' should fail")
	}
	if result.Severity != quality.Critical {
		t.Errorf("ch16 should be Critical, got %v", result.Severity)
	}
}

func TestIsBlockingSeverityIncludesCritical(t *testing.T) {
	if !isBlockingSeverity(quality.Critical) {
		t.Errorf("isBlockingSeverity should return true for Critical")
	}
	if !isBlockingSeverity(quality.Error) {
		t.Errorf("isBlockingSeverity should return true for Error")
	}
	if !isBlockingSeverity(quality.Blocker) {
		t.Errorf("isBlockingSeverity should return true for Blocker")
	}
	if isBlockingSeverity(quality.Warn) {
		t.Errorf("isBlockingSeverity should return false for Warn")
	}
	if isBlockingSeverity(quality.Info) {
		t.Errorf("isBlockingSeverity should return false for Info")
	}
}

func TestChapterAnchorConflictValidator_Ch06CatchesGraduationCertificate(t *testing.T) {
	p := &Plugin{chapterNum: 6}
	v := &chapterAnchorConflictValidator{p: p}

	badText := "毕业证书是红色的，封皮上印着烫金大字。"
	p.chapterText = badText
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Errorf("ch06 with '毕业证书' should fail, got passed")
	}
	if result.Severity != quality.Critical {
		t.Errorf("ch06 '毕业证书' should be Critical, got %v", result.Severity)
	}
}

func TestRelationshipStateValidator_Ch08CatchesNoReasonExplanations(t *testing.T) {
	p := &Plugin{chapterNum: 8}
	v := &relationshipStateValidator{p: p}

	texts := []string{
		"她没有理由了，只能关窗。",
		"他没有理由了。她身上没有药味了。",
	}
	for _, badText := range texts {
		p.chapterText = badText
		result, _ := v.Validate(context.Background(), quality.ValidationInput{})
		if result.Passed {
			t.Errorf("ch08 with explanatory %q should fail, got passed", badText)
		}
		if result.Severity != quality.Critical {
			t.Errorf("ch08 %q should be Critical, got %v", badText, result.Severity)
		}
	}
}

func TestRelationshipStateValidator_Ch02CatchesSevenClass(t *testing.T) {
	p := &Plugin{chapterNum: 2}
	v := &relationshipStateValidator{p: p}

	badText := "七班在三楼。"
	p.chapterText = badText
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Errorf("ch02 with '七班' should fail")
	}
	if result.Severity != quality.Critical {
		t.Errorf("ch02 '七班' should be Critical, got %v", result.Severity)
	}

	// ch07 should allow 七班
	p2 := &Plugin{chapterNum: 7}
	v2 := &relationshipStateValidator{p: p2}
	p2.chapterText = "七班和三班不在同一层。"
	result2, _ := v2.Validate(context.Background(), quality.ValidationInput{})
	if !result2.Passed {
		t.Errorf("ch07 with '七班' should pass, got fail: %v", result2.Details["issues"])
	}
}

func TestRelationshipStateValidator_Ch03To06CatchesAdjacentClass(t *testing.T) {
	for _, ch := range []int{3, 4, 5, 6} {
		p := &Plugin{chapterNum: ch}
		v := &relationshipStateValidator{p: p}
		p.chapterText = "隔壁班的那个男生。"
		result, _ := v.Validate(context.Background(), quality.ValidationInput{})
		if result.Passed {
			t.Errorf("ch%d with '隔壁班' should fail", ch)
		}
		if result.Severity != quality.Critical {
			t.Errorf("ch%d '隔壁班' should be Critical, got %v", ch, result.Severity)
		}
	}
}

func TestRelationshipStateValidator_Ch02WrongActorUmbrella(t *testing.T) {
	p := &Plugin{chapterNum: 2}
	v := &relationshipStateValidator{p: p}

	// Wrong actor: 林小满递伞 should fail — only 江辞 should perform the action
	badText := "下雨了，林小满把伞递给她。"
	p.chapterText = badText
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Errorf("ch02 with '林小满递伞' should fail (wrong actor)")
	}
	checkFailed := false
	if issues, ok := result.Details["issues"]; ok {
		for _, iss := range issues.([]string) {
			if contains(iss, "林小满") && contains(iss, "江辞") {
				checkFailed = true
			}
		}
	}
	if !checkFailed {
		t.Errorf("ch02 wrong-actor: expected error mentioning 林小满 and 江辞, got %v", result.Details["issues"])
	}
}

func TestRelationshipStateValidator_Ch02MissingActionSkeleton(t *testing.T) {
	p := &Plugin{chapterNum: 2}
	v := &relationshipStateValidator{p: p}

	// Entirely missing the umbrella action skeleton
	badText := "今天天气很好，阳光照在梧桐树上。宋晚背着书包走到学校。江辞已经在座位上了。"
	p.chapterText = badText
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Errorf("ch02 without umbrella skeleton should fail")
	}
}

func TestRelationshipStateValidator_Ch02CoreActionSequence(t *testing.T) {
	p := &Plugin{chapterNum: 2}
	v := &relationshipStateValidator{p: p}

	// Correct sequence in order
	goodText := "江辞从后面递过来一把伞。他自己走进雨里，书包淋湿了。"
	p.chapterText = goodText
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if !result.Passed {
		t.Errorf("ch02 with correct action sequence should pass, got fail: %v", result.Details["issues"])
	}

	// Wrong order: "书包湿了" before "递伞"
	wrongOrderText := "江辞的书包湿了。他递伞给她，然后走进雨里。"
	p.chapterText = wrongOrderText
	result2, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if !result2.Passed {
		t.Errorf("ch02 with actions but wrong order should still pass (order-tolerant), got: %v", result2.Details["issues"])
	}
}

func TestRelationshipStateValidator_Ch02ReversedActors(t *testing.T) {
	p := &Plugin{chapterNum: 2}
	v := &relationshipStateValidator{p: p}

	// Wrong direction: 宋晚递伞 to 江辞
	reversedText := "宋晚递了一把伞给江辞。"
	p.chapterText = reversedText
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Errorf("ch02 with '宋晚递伞给江辞' should fail (江辞 should be the giver)")
	}
}

func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}

// TestGateStrategy_BlockingValidatorStopsTask verifies that a validator
// returning quality.Critical causes the pipeline to stop (fail-closed).
func TestGateStrategy_BlockingValidatorStopsTask(t *testing.T) {
	p := &Plugin{chapterNum: 6}
	v := &chapterAnchorConflictValidator{p: p}

	// ch06 conflictTerms include "大学" — this should emit Critical
	p.chapterText = "她回到了大学宿舍。住了四年。"
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Fatal("ch06 with '大学' should fail")
	}
	if result.Severity != quality.Critical {
		t.Fatalf("expected Critical severity, got %v", result.Severity)
	}
	if !isBlockingSeverity(result.Severity) {
		t.Fatal("Critical severity should be blocking")
	}

	// Verify that isBlockingSeverity returns true
	if !isBlockingSeverity(quality.Critical) {
		t.Error("isBlockingSeverity(Critical) should be true")
	}
	if !isBlockingSeverity(quality.Blocker) {
		t.Error("isBlockingSeverity(Blocker) should be true")
	}
}

// TestGateStrategy_NonBlockingWarnContinues verifies that a validator
// returning quality.Warn does NOT trigger fail-closed.
func TestGateStrategy_NonBlockingWarnContinues(t *testing.T) {
	// Warn is not blocking
	if isBlockingSeverity(quality.Warn) {
		t.Error("isBlockingSeverity(Warn) should be false")
	}
	if isBlockingSeverity(quality.Info) {
		t.Error("isBlockingSeverity(Info) should be false")
	}
}

// TestGateStrategy_AnchorValidatorUsesCritical verifies that the
// chapterAnchorConflictValidator returns Critical for actual violations.
func TestGateStrategy_AnchorValidatorUsesCritical(t *testing.T) {
	p := &Plugin{chapterNum: 6}
	v := &chapterAnchorConflictValidator{p: p}

	// "毕业证书" should be Critical
	p.chapterText = "她接过毕业证书。"
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Severity != quality.Critical {
		t.Errorf("expected Critical for conflict term, got %v", result.Severity)
	}
	if !isBlockingSeverity(result.Severity) {
		t.Errorf("Critical severity should be blocking")
	}
}

// TestGateStrategy_RelationshipValidatorUsesCritical verifies that
// relationshipStateValidator returns Critical for mustNot violations.
func TestGateStrategy_RelationshipValidatorUsesCritical(t *testing.T) {
	p := &Plugin{chapterNum: 2}
	v := &relationshipStateValidator{p: p}

	// "隔壁班" should be Critical
	p.chapterText = "隔壁班的那个男生"
	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Severity != quality.Critical {
		t.Errorf("expected Critical for '隔壁班', got %v", result.Severity)
	}
	if !isBlockingSeverity(result.Severity) {
		t.Errorf("Critical should be blocking")
	}

	// ch02 with fully correct text should pass (not blocking, not failed)
	pGood := &Plugin{chapterNum: 2}
	vGood := &relationshipStateValidator{p: pGood}
	pGood.chapterText = "班上那个男生，叫江辞。下雨了，江辞把伞递给她，自己走进雨里。他的书包湿了。"
	result2, _ := vGood.Validate(context.Background(), quality.ValidationInput{})
	if !result2.Passed {
		t.Errorf("correct ch02 text should pass, got: %v", result2.Details["issues"])
	}
}

func TestGateStrategy_StructuralComplianceRejectsChapterIdentityDrift(t *testing.T) {
	p := &Plugin{
		chapterNum:  1,
		chapterText: "# 第2章 宝塔路\n\n宋晚走在宝塔路上，梧桐树的叶子落了一地。",
		chaptersDef: AllChapters[:3],
	}
	v := &structuralComplianceValidator{p: p}

	result, _ := v.Validate(context.Background(), quality.ValidationInput{})
	if result.Passed {
		t.Fatal("expected chapter identity drift to fail")
	}
	if result.Severity != quality.Error {
		t.Fatalf("expected Error severity, got %v", result.Severity)
	}
	issues, ok := result.Details["issues"].([]string)
	if !ok || len(issues) == 0 {
		t.Fatalf("expected issues in details, got %v", result.Details)
	}
	found := false
	for _, issue := range issues {
		if strings.Contains(issue, "chapter identity") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected chapter identity issue, got %v", issues)
	}
}

// TestWriteChapterWithMeta verifies that WriteChapterWithMeta creates
// both chNN.txt and chNN.meta.json in the same directory.
func TestWriteChapterWithMeta(t *testing.T) {
	dir := t.TempDir()

	// Write chapter 6 with some text
	err := WriteChapterWithMeta(dir, 6, "信", "毕业了。白色信封。背面有字。",
		SourceRuntimeGenerate, "task_test_001", "api:deepseek-v4-pro", 0)
	if err != nil {
		t.Fatalf("WriteChapterWithMeta failed: %v", err)
	}

	// Check ch06.txt exists
	txtPath := filepath.Join(dir, "ch06.txt")
	if _, err := os.Stat(txtPath); os.IsNotExist(err) {
		t.Errorf("ch06.txt not written")
	}

	// Check ch06.meta.json exists
	metaPath := filepath.Join(dir, "ch06.meta.json")
	if _, err := os.Stat(metaPath); os.IsNotExist(err) {
		t.Errorf("ch06.meta.json not written")
	}

	// Validate meta content
	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatalf("read meta: %v", err)
	}
	var meta ChapterMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatalf("unmarshal meta: %v", err)
	}
	if meta.Chapter != 6 {
		t.Errorf("expected chapter 6, got %d", meta.Chapter)
	}
	if meta.Source != SourceRuntimeGenerate {
		t.Errorf("expected source %q, got %q", SourceRuntimeGenerate, meta.Source)
	}
	if meta.InputHash == "" {
		t.Error("input_hash should not be empty")
	}
}

// TestWriteChapterWithMeta_RevisionSource verifies source field for revision.
func TestWriteChapterWithMeta_RevisionSource(t *testing.T) {
	dir := t.TempDir()
	err := WriteChapterWithMeta(dir, 8, "八百米", "她跑完了。",
		SourceRevisionDirect, "", "api:deepseek-v4-pro", 1)
	if err != nil {
		t.Fatalf("WriteChapterWithMeta failed: %v", err)
	}

	metaPath := filepath.Join(dir, "ch08.meta.json")
	data, _ := os.ReadFile(metaPath)
	var meta ChapterMeta
	json.Unmarshal(data, &meta)
	if meta.Source != SourceRevisionDirect {
		t.Errorf("expected source %q, got %q", SourceRevisionDirect, meta.Source)
	}
	if meta.RevisionRound != 1 {
		t.Errorf("expected revision_round 1, got %d", meta.RevisionRound)
	}
}

// TestWriteChapterProvenanceSummary verifies the summary aggregates meta files.
func TestWriteChapterProvenanceSummary(t *testing.T) {
	dir := t.TempDir()
	chaptersDir := filepath.Join(dir, "chapters")
	os.MkdirAll(chaptersDir, 0755)

	// Write two chapters with meta
	WriteChapterWithMeta(chaptersDir, 1, "保温杯", "text1", SourceRuntimeGenerate, "t1", "api", 0)
	WriteChapterWithMeta(chaptersDir, 2, "宝塔路", "text2", SourceRuntimeGenerate, "t1", "api", 0)

	// Generate summary
	WriteChapterProvenanceSummary(chaptersDir, "t1", "api")

	// Check summary file exists in parent dir
	summaryPath := filepath.Join(dir, "provenance.json")
	if _, err := os.Stat(summaryPath); os.IsNotExist(err) {
		t.Errorf("provenance.json not written at %s", summaryPath)
	}

	// Validate content
	data, _ := os.ReadFile(summaryPath)
	var summary map[string]interface{}
	json.Unmarshal(data, &summary)
	if summary["task_id"] != "t1" {
		t.Errorf("expected task_id t1, got %v", summary["task_id"])
	}
	chapters := summary["chapters"].([]interface{})
	if len(chapters) != 2 {
		t.Errorf("expected 2 chapters in summary, got %d", len(chapters))
	}
}
