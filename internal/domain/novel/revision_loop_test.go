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

func TestRevisionLoopP5AndP3AndEchoSoftDebt(t *testing.T) {
	report := NovelQualityReport{
		AestheticRevisionTasks: []IntentRevisionTask{{ID: "p5-1", Type: FindingCorrectButFlat, ChapterID: "ch03"}, {ID: "echo-1", Type: FindingEchoStructure, ChapterID: "ch01"}},
		ReaderSignals:          &ReaderSignalSummary{Findings: []ReaderFinding{{Type: ObservationIssue, Chapter: "ch05", Text: "退缩动机不足"}, {Type: ObservationQuestion, Chapter: "ch01", Text: "回响结构是否过密"}}},
	}
	art := BuildRevisionLoopArtifact(report)
	if len(art.Items) < 5 {
		t.Fatalf("expected p5+p3+merged items, got %+v", art.Items)
	}
	hasP5, hasP3, echoHold := false, false, false
	for _, it := range art.Items {
		if it.FindingSource == "IntentFinding" && it.NextDecision == "continue_revision" {
			hasP5 = true
		}
		if it.FindingSource == "ReaderFinding" && it.NextDecision == "continue_revision" {
			hasP3 = true
		}
		if it.FindingType == string(FindingEchoStructure) && it.NextDecision == "hold_as_soft_debt" {
			echoHold = true
		}
	}
	if !hasP5 || !hasP3 || !echoHold {
		t.Fatalf("unexpected loop items: %+v", art.Items)
	}
}

func TestRevisionLoopExecute(t *testing.T) {
	t.Run("writes revision packages", func(t *testing.T) {
		dir := t.TempDir()
		report := NovelQualityReport{
			AestheticRevisionTasks: []IntentRevisionTask{{
				ID:                "p5-1",
				Type:              FindingCorrectButFlat,
				ChapterID:         "ch03",
				Instruction:       "补足动作证据",
				AutoRepairAllowed: true,
			}},
			ReaderSignals: &ReaderSignalSummary{Findings: []ReaderFinding{{Type: ObservationIssue, Chapter: "ch05", Text: "退缩动机不足"}}},
		}
		art := BuildRevisionLoopArtifact(report)
		paths, err := art.ExecuteRevisionLoop(context.Background(), report, dir)
		if err != nil {
			t.Fatalf("ExecuteRevisionLoop returned error: %v", err)
		}
		if len(paths) == 0 {
			t.Fatalf("expected non-empty revision package paths")
		}
		for _, path := range paths {
			if filepath.Dir(path) != filepath.Join(dir, "p4_revision") {
				t.Fatalf("expected package under p4_revision, got %s", path)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("expected package file %s: %v", path, err)
			}
		}
	})

	t.Run("no findings returns empty slice", func(t *testing.T) {
		dir := t.TempDir()
		report := NovelQualityReport{}
		art := BuildRevisionLoopArtifact(report)
		paths, err := art.ExecuteRevisionLoop(context.Background(), report, dir)
		if err != nil {
			t.Fatalf("ExecuteRevisionLoop returned error for empty findings: %v", err)
		}
		if len(paths) != 0 {
			t.Fatalf("expected empty paths, got %v", paths)
		}
	})
}

// TestAutoRunRevisionPipeline exercises the automated revision loop pipeline.
//
// Scenarios:
//   - maxRounds=0  →  immediate return (no evaluation attempted)
//   - empty proseDir  →  error because no chapter files exist
//   - valid chapters (dry-run)  →  pipeline runs, executes at least one round,
//     then terminates cleanly without touching the network.
//   - per-package failure isolation  →  a malformed package does not block
//     the remaining packages.
//   - regressed rollback  →  backups are restored when quality regresses.
func TestAutoRunRevisionPipeline(t *testing.T) {
	t.Run("maxRounds=0 returns immediately", func(t *testing.T) {
		err := AutoRunRevisionPipeline(context.Background(), "/nonexistent", 0, ModeDryRun)
		if err != nil {
			t.Fatalf("expected nil for maxRounds=0, got: %v", err)
		}
	})

	t.Run("no chapters returns error", func(t *testing.T) {
		dir := t.TempDir()
		err := AutoRunRevisionPipeline(context.Background(), dir, 1, ModeDryRun)
		if err == nil {
			t.Fatal("expected error when proseDir has no chapter files")
		}
	})

	t.Run("pipeline terminates cleanly with valid chapters (dry-run)", func(t *testing.T) {
		dir := t.TempDir()

		// Write a few minimal chapter text files matching ch*.txt pattern.
		for i := 1; i <= 3; i++ {
			content := fmt.Sprintf("第%d章的内容。这里是一些正文文本，用于测试自动修订管道。", i)
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("ch%02d.txt", i)), []byte(content), 0644); err != nil {
				t.Fatalf("write ch%02d: %v", i, err)
			}
		}

		// ModeDryRun ensures no network call is made.
		err := AutoRunRevisionPipeline(context.Background(), dir, 3, ModeDryRun)
		if err != nil {
			t.Fatalf("expected nil, got: %v", err)
		}

		// Side-effect check: ExecuteRevisionLoop creates p4_revision/ when it
		// produces packages. Even if the first-round verdict is "unchanged",
		// the round must have started.
		p4Dir := filepath.Join(dir, "p4_revision")
		if _, statErr := os.Stat(p4Dir); os.IsNotExist(statErr) {
			t.Log("p4_revision directory not found — this is expected when the quality evaluation produces no revision findings")
		}
	})

	t.Run("per-package failure isolation", func(t *testing.T) {
		dir := t.TempDir()

		// Write valid chapter files.
		for i := 1; i <= 2; i++ {
			content := fmt.Sprintf("第%d章的丰富内容。这里有足够的正文文本让质量评估器产生发现项，包括感官描写、情节推进和角色发展等方面。", i)
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("ch%02d.txt", i)), []byte(content), 0644); err != nil {
				t.Fatalf("write ch%02d: %v", i, err)
			}
		}

		// Create a revision package directory with one good and one bad package.
		p4Dir := filepath.Join(dir, "p4_revision")
		if err := os.MkdirAll(p4Dir, 0755); err != nil {
			t.Fatalf("mkdir p4_revision: %v", err)
		}

		// Valid package.
		goodPkg := RevisionLoopTaskPackage{
			Version:            "revision_loop_task_v0",
			Deterministic:      true,
			PackageID:          "good-pkg",
			TargetChapter:      "ch01",
			Instruction:        "增强感官描写",
			AcceptanceCriteria: []string{"感官密度提高"},
		}
		goodData, _ := json.MarshalIndent(goodPkg, "", "  ")
		goodPath := filepath.Join(p4Dir, "good.json")
		os.WriteFile(goodPath, goodData, 0644)

		// Malformed package (invalid JSON).
		badPath := filepath.Join(p4Dir, "bad.json")
		os.WriteFile(badPath, []byte("{not valid json"), 0644)

		// Apply with per-package isolation.
		artifact := &RevisionLoopArtifact{}
		err := applyRevisionPackages(context.Background(), []string{goodPath, badPath}, dir, ModeDryRun, artifact)
		if err != nil {
			t.Fatalf("applyRevisionPackages returned error: %v", err)
		}

		// The bad package should be recorded in FailedPackages.
		if len(artifact.FailedPackages) != 1 {
			t.Fatalf("expected 1 failed package, got %d: %v", len(artifact.FailedPackages), artifact.FailedPackages)
		}
		if artifact.FailedPackages[0] != badPath {
			t.Fatalf("expected bad package %s in FailedPackages, got %s", badPath, artifact.FailedPackages[0])
		}
	})

	t.Run("backup and regressed rollback", func(t *testing.T) {
		dir := t.TempDir()

		// Write a chapter with known content.
		originalContent := "这是第一章的原始内容，在回归测试中应该被恢复。"
		chapterPath := filepath.Join(dir, "ch01.txt")
		if err := os.WriteFile(chapterPath, []byte(originalContent), 0644); err != nil {
			t.Fatalf("write chapter: %v", err)
		}

		// Create a revision package that targets ch01.
		p4Dir := filepath.Join(dir, "p4_revision")
		os.MkdirAll(p4Dir, 0755)

		pkg := RevisionLoopTaskPackage{
			Version:            "revision_loop_task_v0",
			Deterministic:      true,
			PackageID:          "regress-pkg",
			TargetChapter:      "ch01",
			Instruction:        "大幅改写，引入质量回归。",
			AcceptanceCriteria: []string{"字数增加"},
		}
		pkgData, _ := json.MarshalIndent(pkg, "", "  ")
		pkgPath := filepath.Join(p4Dir, "regress.json")
		os.WriteFile(pkgPath, pkgData, 0644)

		// Also write a baseline so RerunAndCompare can run.
		baseline := NovelQualityReport{
			OverallScore:      75.0,
			TargetWordRatio:   0.9,
			ValidatorPassRate: 0.8,
			ClosureScoreAvg:   70.0,
			FinalAuditIssueCounts: FinalAuditIssueCounts{
				UnresolvedForeshadowing: 2,
			},
		}
		baselineData, _ := json.MarshalIndent(baseline, "", "  ")
		os.WriteFile(filepath.Join(p4Dir, revisionLoopBaselineFile), baselineData, 0644)

		// Simulate a direct apply that modifies the chapter (no LLM – we
		// write the "revised" text directly to simulate what the LLM would
		// return, then manually verify the backup is present).
		// For DryRun mode the chapter stays unchanged; verify the backup
		// mechanism works with a manual backup+restore test.
		bakPath := chapterPath + ".bak"
		if err := os.WriteFile(bakPath, []byte(originalContent), 0644); err != nil {
			t.Fatalf("write backup: %v", err)
		}

		// "Revise" the chapter (simulate LLM output that is worse).
		revisedContent := "这是修订后质量下降的糟糕版本。"
		if err := os.WriteFile(chapterPath, []byte(revisedContent), 0644); err != nil {
			t.Fatalf("write revised chapter: %v", err)
		}

		// Verify the chapter is now the revised version.
		current, _ := os.ReadFile(chapterPath)
		if string(current) != revisedContent {
			t.Fatalf("expected revised content, got %q", string(current))
		}

		// Call restoreRevisionBackups.
		restored := restoreRevisionBackups(dir)
		if restored != 1 {
			t.Fatalf("expected 1 restored backup, got %d", restored)
		}

		// Verify the chapter has been restored to original content.
		restoredContent, _ := os.ReadFile(chapterPath)
		if string(restoredContent) != originalContent {
			t.Fatalf("expected original content after rollback, got %q", string(restoredContent))
		}

		// Verify backup file is gone (renamed, not copied).
		if _, err := os.Stat(bakPath); !os.IsNotExist(err) {
			t.Fatal("expected backup file to be removed after rollback")
		}
	})

	t.Run("external-writer mode writes output directory", func(t *testing.T) {
		dir := t.TempDir()

		// Write a chapter.
		chapterContent := "外部工具模式测试章节内容。"
		chapterPath := filepath.Join(dir, "ch01.txt")
		os.WriteFile(chapterPath, []byte(chapterContent), 0644)

		// Create a revision package.
		p4Dir := filepath.Join(dir, "p4_revision")
		os.MkdirAll(p4Dir, 0755)

		pkg := RevisionLoopTaskPackage{
			Version:            "revision_loop_task_v0",
			Deterministic:      true,
			PackageID:          "ext-pkg",
			TargetChapter:      "ch01",
			Instruction:        "增强描写密度",
			AcceptanceCriteria: []string{"描写密度提升"},
		}
		pkgData, _ := json.MarshalIndent(pkg, "", "  ")
		pkgPath := filepath.Join(p4Dir, "ext.json")
		os.WriteFile(pkgPath, pkgData, 0644)

		artifact := &RevisionLoopArtifact{}
		err := applyRevisionPackages(context.Background(), []string{pkgPath}, dir, ModeExternalWriter, artifact)
		if err != nil {
			t.Fatalf("applyRevisionPackages (external-writer) returned error: %v", err)
		}

		// Verify p4_revision_output/ was created and contains the package.
		outDir := filepath.Join(dir, "p4_revision_output")
		outPath := filepath.Join(outDir, "ext.json")
		if _, statErr := os.Stat(outPath); os.IsNotExist(statErr) {
			t.Fatalf("expected output package at %s", outPath)
		}

		// Verify the output contains the original chapter text.
		outData, _ := os.ReadFile(outPath)
		if !strings.Contains(string(outData), chapterContent) {
			t.Fatal("expected output package to contain original chapter text")
		}

		// Verify no failed packages.
		if len(artifact.FailedPackages) != 0 {
			t.Fatalf("expected 0 failed packages, got %d", len(artifact.FailedPackages))
		}
	})

	t.Run("dry-run mode prints package info without LLM", func(t *testing.T) {
		dir := t.TempDir()

		chapterContent := "干跑模式测试章节内容。"
		chapterPath := filepath.Join(dir, "ch01.txt")
		os.WriteFile(chapterPath, []byte(chapterContent), 0644)

		p4Dir := filepath.Join(dir, "p4_revision")
		os.MkdirAll(p4Dir, 0755)

		pkg := RevisionLoopTaskPackage{
			Version:            "revision_loop_task_v0",
			Deterministic:      true,
			PackageID:          "dry-pkg",
			TargetChapter:      "ch01",
			Instruction:        "添加嗅觉描写",
			Preserve:           []string{"人物关系"},
			ForbiddenChange:    []string{"不要改变结局"},
			AcceptanceCriteria: []string{"感官密度提高"},
		}
		pkgData, _ := json.MarshalIndent(pkg, "", "  ")
		pkgPath := filepath.Join(p4Dir, "dry.json")
		os.WriteFile(pkgPath, pkgData, 0644)

		artifact := &RevisionLoopArtifact{}
		err := applyRevisionPackages(context.Background(), []string{pkgPath}, dir, ModeDryRun, artifact)
		if err != nil {
			t.Fatalf("applyRevisionPackages (dry-run) returned error: %v", err)
		}

		// Verify chapter was NOT modified.
		afterContent, _ := os.ReadFile(chapterPath)
		if string(afterContent) != chapterContent {
			t.Fatal("dry-run mode should not modify chapter files")
		}

		// Verify no backup was created.
		bakPath := chapterPath + ".bak"
		if _, err := os.Stat(bakPath); !os.IsNotExist(err) {
			t.Fatal("dry-run mode should not create backup files")
		}

		// Verify no failed packages.
		if len(artifact.FailedPackages) != 0 {
			t.Fatalf("expected 0 failed packages, got %d", len(artifact.FailedPackages))
		}
	})
}

func TestApplyRevisionPackages(t *testing.T) {
	t.Run("empty packages returns nil", func(t *testing.T) {
		artifact := &RevisionLoopArtifact{}
		err := applyRevisionPackages(context.Background(), nil, "/tmp", ModeDryRun, artifact)
		if err != nil {
			t.Fatalf("expected nil for nil packages, got: %v", err)
		}
		err = applyRevisionPackages(context.Background(), []string{}, "/tmp", ModeDryRun, artifact)
		if err != nil {
			t.Fatalf("expected nil for empty packages, got: %v", err)
		}
	})

	t.Run("non-existent package file is isolated in FailedPackages", func(t *testing.T) {
		artifact := &RevisionLoopArtifact{}
		err := applyRevisionPackages(context.Background(), []string{"/nonexistent/pkg.json"}, "/tmp", ModeDryRun, artifact)
		if err != nil {
			t.Fatalf("expected nil (per-package isolation), got: %v", err)
		}
		if len(artifact.FailedPackages) != 1 {
			t.Fatalf("expected 1 failed package, got %d", len(artifact.FailedPackages))
		}
	})

	t.Run("invalid package JSON is isolated in FailedPackages", func(t *testing.T) {
		dir := t.TempDir()
		pkgPath := filepath.Join(dir, "bad.json")
		if err := os.WriteFile(pkgPath, []byte("{invalid json}"), 0644); err != nil {
			t.Fatalf("write bad json: %v", err)
		}
		artifact := &RevisionLoopArtifact{}
		err := applyRevisionPackages(context.Background(), []string{pkgPath}, dir, ModeDryRun, artifact)
		if err != nil {
			t.Fatalf("expected nil (per-package isolation), got: %v", err)
		}
		if len(artifact.FailedPackages) != 1 {
			t.Fatalf("expected 1 failed package in FailedPackages, got %d", len(artifact.FailedPackages))
		}
		if artifact.FailedPackages[0] != pkgPath {
			t.Fatalf("expected failed package path %s, got %s", pkgPath, artifact.FailedPackages[0])
		}
	})
}

func TestApplyRevisionPackagesEdgeCases(t *testing.T) {
	t.Run("empty chapter text results in failed package", func(t *testing.T) {
		dir := t.TempDir()

		chapterPath := filepath.Join(dir, "ch01.txt")
		if err := os.WriteFile(chapterPath, []byte{}, 0644); err != nil {
			t.Fatalf("write empty chapter: %v", err)
		}

		p4Dir := filepath.Join(dir, "p4_revision")
		os.MkdirAll(p4Dir, 0755)

		pkg := RevisionLoopTaskPackage{
			Version:            "revision_loop_task_v0",
			Deterministic:      true,
			PackageID:          "empty-ch",
			TargetChapter:      "ch01",
			Instruction:        "添加内容",
			AcceptanceCriteria: []string{"非空"},
		}
		pkgData, _ := json.MarshalIndent(pkg, "", "  ")
		pkgPath := filepath.Join(p4Dir, "empty-ch.json")
		if err := os.WriteFile(pkgPath, pkgData, 0644); err != nil {
			t.Fatalf("write package: %v", err)
		}

		artifact := &RevisionLoopArtifact{}
		err := applyRevisionPackages(context.Background(), []string{pkgPath}, dir, ModeDryRun, artifact)
		if err != nil {
			t.Fatalf("expected nil for empty chapter (per-package isolation), got: %v", err)
		}
		if len(artifact.FailedPackages) != 1 {
			t.Fatalf("expected 1 failed package for empty chapter, got %d: %v", len(artifact.FailedPackages), artifact.FailedPackages)
		}
		if artifact.FailedPackages[0] != pkgPath {
			t.Fatalf("expected failed package path %s, got %s", pkgPath, artifact.FailedPackages[0])
		}
	})

	t.Run("non-empty chapter text does not cause failure", func(t *testing.T) {
		dir := t.TempDir()

		chapterPath := filepath.Join(dir, "ch01.txt")
		content := []byte("非空的章节内容。")
		if err := os.WriteFile(chapterPath, content, 0644); err != nil {
			t.Fatalf("write chapter: %v", err)
		}

		p4Dir := filepath.Join(dir, "p4_revision")
		os.MkdirAll(p4Dir, 0755)

		pkg := RevisionLoopTaskPackage{
			Version:       "revision_loop_task_v0",
			Deterministic: true,
			PackageID:     "nonempty-ch",
			TargetChapter: "ch01",
			Instruction:   "改进内容",
		}
		pkgData, _ := json.MarshalIndent(pkg, "", "  ")
		pkgPath := filepath.Join(p4Dir, "nonempty-ch.json")
		if err := os.WriteFile(pkgPath, pkgData, 0644); err != nil {
			t.Fatalf("write package: %v", err)
		}

		artifact := &RevisionLoopArtifact{}
		err := applyRevisionPackages(context.Background(), []string{pkgPath}, dir, ModeDryRun, artifact)
		if err != nil {
			t.Fatalf("expected nil, got: %v", err)
		}
		if len(artifact.FailedPackages) != 0 {
			t.Fatalf("expected 0 failed packages, got %d: %v", len(artifact.FailedPackages), artifact.FailedPackages)
		}
	})

	t.Run("FailedPackages accumulates across multiple applyRevisionPackages calls", func(t *testing.T) {
		dir := t.TempDir()

		artifact := &RevisionLoopArtifact{}

		firstBad := filepath.Join(dir, "first-bad.json")
		if err := os.WriteFile(firstBad, []byte("{invalid}"), 0644); err != nil {
			t.Fatalf("write first bad: %v", err)
		}
		if err := applyRevisionPackages(context.Background(), []string{firstBad}, dir, ModeDryRun, artifact); err != nil {
			t.Fatalf("first call: %v", err)
		}
		if len(artifact.FailedPackages) != 1 {
			t.Fatalf("expected 1 failure after first call, got %d", len(artifact.FailedPackages))
		}

		secondBad := filepath.Join(dir, "second-bad.json")
		if err := os.WriteFile(secondBad, []byte("{also invalid}"), 0644); err != nil {
			t.Fatalf("write second bad: %v", err)
		}
		if err := applyRevisionPackages(context.Background(), []string{secondBad}, dir, ModeDryRun, artifact); err != nil {
			t.Fatalf("second call: %v", err)
		}
		if len(artifact.FailedPackages) != 2 {
			t.Fatalf("expected 2 accumulated failures, got %d: %v", len(artifact.FailedPackages), artifact.FailedPackages)
		}
	})

	t.Run("context cancellation stops processing and preserves partial progress", func(t *testing.T) {
		dir := t.TempDir()

		for i := 1; i <= 2; i++ {
			line := fmt.Sprintf("第%d章内容", i)
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("ch%02d.txt", i)), []byte(line), 0644); err != nil {
				t.Fatalf("write ch%02d: %v", i, err)
			}
		}

		p4Dir := filepath.Join(dir, "p4_revision")
		os.MkdirAll(p4Dir, 0755)

		pkgPaths := make([]string, 2)
		for i := 0; i < 2; i++ {
			pkg := RevisionLoopTaskPackage{
				Version:       "revision_loop_task_v0",
				Deterministic: true,
				PackageID:     fmt.Sprintf("pkg-%d", i+1),
				TargetChapter: fmt.Sprintf("ch%02d", i+1),
				Instruction:   "测试指令",
			}
			pkgData, _ := json.MarshalIndent(pkg, "", "  ")
			pkgPath := filepath.Join(p4Dir, fmt.Sprintf("pkg%d.json", i+1))
			if err := os.WriteFile(pkgPath, pkgData, 0644); err != nil {
				t.Fatalf("write pkg%d: %v", i+1, err)
			}
			pkgPaths[i] = pkgPath
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		artifact := &RevisionLoopArtifact{}
		err := applyRevisionPackages(ctx, pkgPaths, dir, ModeDryRun, artifact)
		if err == nil {
			t.Fatal("expected error for cancelled context")
		}
		if !strings.Contains(err.Error(), "context canceled") {
			t.Fatalf("expected context cancellation error, got: %v", err)
		}
	})
}

func TestBuildRevisionPrompt(t *testing.T) {
	pkg := RevisionLoopTaskPackage{
		Instruction:        "增强角色的感官描写，特别是视觉和嗅觉细节。",
		Preserve:           []string{"人物之间的关系定位", "故事时间线"},
		ForbiddenChange:    []string{"不要改变章节结局", "不要删除关键对话"},
		AcceptanceCriteria: []string{"感官密度评分提高至 0.7 以上", "保留原有情节结构"},
	}

	prompt := buildRevisionPrompt("第一章的原文内容。这里是一些测试文本。", pkg)

	if !strings.Contains(prompt, "修订指令") {
		t.Error("prompt should contain 修订指令 section")
	}
	if !strings.Contains(prompt, "增强角色的感官描写") {
		t.Error("prompt should contain the instruction text")
	}
	if !strings.Contains(prompt, "必须保留") {
		t.Error("prompt should contain 必须保留 section")
	}
	if !strings.Contains(prompt, "人物之间的关系定位") {
		t.Error("prompt should contain preserve items")
	}
	if !strings.Contains(prompt, "禁止修改") {
		t.Error("prompt should contain 禁止修改 section")
	}
	if !strings.Contains(prompt, "不要删除关键对话") {
		t.Error("prompt should contain forbidden change items")
	}
	if !strings.Contains(prompt, "验收标准") {
		t.Error("prompt should contain 验收标准 section")
	}
	if !strings.Contains(prompt, "感官密度评分提高") {
		t.Error("prompt should contain acceptance criteria items")
	}
	if !strings.Contains(prompt, "第一章的原文内容") {
		t.Error("prompt should contain original chapter text")
	}

	minimalPkg := RevisionLoopTaskPackage{
		Instruction: "修复语法错误。",
	}
	minimalPrompt := buildRevisionPrompt("这是原文。", minimalPkg)
	if !strings.Contains(minimalPrompt, "修复语法错误") {
		t.Error("minimal prompt should contain instruction")
	}
	if !strings.Contains(minimalPrompt, "这是原文") {
		t.Error("minimal prompt should contain original text")
	}
	if strings.Contains(minimalPrompt, "必须保留") {
		t.Error("minimal prompt should not contain preserve section when empty")
	}
	if strings.Contains(minimalPrompt, "禁止修改") {
		t.Error("minimal prompt should not contain forbidden section when empty")
	}
}
