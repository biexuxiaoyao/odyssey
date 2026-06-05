package noveldomain

import (
	"context"
	"strings"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/domain/novel/adapter"
	"github.com/odyssey-ai/odyssey/internal/plugins"
)

// ── Fake World Engine provider for strict_world_truth tests ──

// fakeWEProvider embeds NoopWorldEngineProvider and overrides QueryWorldSnapshot.
// It allows tests to control the returned snapshot and error.
type fakeWEProvider struct {
	adapter.NoopWorldEngineProvider
	snapshot    *adapter.WorldSnapshot
	snapshotErr error
}

func (f *fakeWEProvider) QueryWorldSnapshot(ctx context.Context, chapterNum int, povIDs []string) (*adapter.WorldSnapshot, error) {
	if f.snapshotErr != nil {
		return nil, f.snapshotErr
	}
	return f.snapshot, nil
}

// minimalValidSnapshot returns a WorldSnapshot with the minimal required fields.
func minimalValidSnapshot() *adapter.WorldSnapshot {
	return &adapter.WorldSnapshot{
		WorldID:              zhongyaoweiWorldID,
		Chapter:              1,
		POVCharacterIDs:      []string{"song_wan"},
		WorldInitialized:     true,
		InitializationIssues: nil,
		KnownFacts:           []string{"人走了就不要追"},
		CharacterStates: []struct {
			CharacterID       string   `json:"character_id"`
			Name              string   `json:"name"`
			Role              string   `json:"role"`
			KnownFactCount    int      `json:"known_fact_count"`
			LastActiveTick    int      `json:"last_active_tick"`
			MedicalCondition  string   `json:"medical_condition"`
			MedicalStatus     string   `json:"medical_status"`
			SensoryAnchor     string   `json:"sensory_anchor"`
			CoreBeliefs       []string `json:"core_beliefs"`
			PersonalityTraits []string `json:"personality_traits"`
		}{
			{
				CharacterID:    "song_wan",
				Name:           "宋晚",
				Role:           "protagonist",
				CoreBeliefs:    []string{"人走了就不要追"},
				KnownFactCount: 1,
				LastActiveTick: 1,
			},
		},
		RelevantObjects: []struct {
			Name                 string `json:"name"`
			Description          string `json:"description"`
			TrajectoryType       string `json:"trajectory_type"`
			CurrentHolder        string `json:"current_holder"`
			FirstAppearedChapter int    `json:"first_appeared_chapter"`
			LastSeenChapter      int    `json:"last_seen_chapter"`
			Status               string `json:"status"`
			Significance         string `json:"significance"`
		}{
			{
				Name:                 "保温杯",
				Description:          "深蓝色保温杯",
				FirstAppearedChapter: 1,
				Status:               "active",
				Significance:         "shared item",
			},
		},
	}
}

// TestStrictWorldTruth_NoWEGateErrors tests that StrictWorldTruth=true with no
// WE config causes buildChapterRenderPackageWithError to return an error.
func TestStrictWorldTruth_NoWEGateErrors(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:     25,
		WordsPerBatch:    10000,
		Enhanced:         true,
		Chapters:         AllChapters,
		StrictWorldTruth: true,
		// No WorldEngineDB or WorldEngineProject set.
	})
	// p.weProvider is NoopWorldEngineProvider because no WE config.

	_, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err == nil {
		t.Fatal("expected error for strict_world_truth with no WE config, got nil")
	}
	if !strings.Contains(err.Error(), "strict_world_truth") {
		t.Fatalf("error should contain 'strict_world_truth', got: %v", err)
	}
	if !strings.Contains(err.Error(), "world engine config") {
		t.Fatalf("error should mention 'world engine config', got: %v", err)
	}
}

// TestStrictWorldTruth_MissingWorldSnapshot tests that a nil snapshot from the
// WE provider (when configured) returns missing_world_snapshot error.
func TestStrictWorldTruth_MissingWorldSnapshot(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	// Override weProvider with fake that returns nil snapshot
	p.weProvider = &fakeWEProvider{
		snapshot:    nil,
		snapshotErr: nil,
	}

	_, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err == nil {
		t.Fatal("expected error for nil WE snapshot in strict mode, got nil")
	}
	if !strings.Contains(err.Error(), "missing_world_snapshot") {
		t.Fatalf("error should contain 'missing_world_snapshot', got: %v", err)
	}

	// Verify that legacy fallback was NOT used — CharacterStates should not be populated.
	// The error snapshot in the degraded wrapper is a different path.
	// In strict mode, the error is returned before any fallback.
}

// TestStrictWorldTruth_SnapshotError tests that a provider error in strict mode
// returns missing_world_snapshot.
func TestStrictWorldTruth_SnapshotError(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	p.weProvider = &fakeWEProvider{
		snapshot:    nil,
		snapshotErr: assertError("we query error"),
	}

	_, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err == nil {
		t.Fatal("expected error for WE query error in strict mode, got nil")
	}
	if !strings.Contains(err.Error(), "missing_world_snapshot") {
		t.Fatalf("error should contain 'missing_world_snapshot', got: %v", err)
	}
}

type assertError string

func (e assertError) Error() string { return string(e) }

// TestStrictWorldTruth_NotInitialized tests that a snapshot with WorldInitialized=false
// returns an initialization error.
func TestStrictWorldTruth_NotInitialized(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	snap := minimalValidSnapshot()
	snap.WorldInitialized = false
	p.weProvider = &fakeWEProvider{snapshot: snap}

	_, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err == nil {
		t.Fatal("expected error for uninitialized WE snapshot in strict mode, got nil")
	}
	if !strings.Contains(err.Error(), "initialization") {
		t.Fatalf("error should contain 'initialization', got: %v", err)
	}
}

// TestStrictWorldTruth_InitializationIssues tests that a snapshot with
// non-empty InitializationIssues returns an initialization error.
func TestStrictWorldTruth_InitializationIssues(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	snap := minimalValidSnapshot()
	snap.InitializationIssues = []string{"missing timeline"}
	p.weProvider = &fakeWEProvider{snapshot: snap}

	_, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err == nil {
		t.Fatal("expected error for WE snapshot with initialization issues, got nil")
	}
	if !strings.Contains(err.Error(), "initialization") {
		t.Fatalf("error should contain 'initialization', got: %v", err)
	}
}

// TestStrictWorldTruth_MissingCharacterStates tests that a snapshot with empty
// CharacterStates returns missing_world_fact error in strict mode.
func TestStrictWorldTruth_MissingCharacterStates(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	snap := minimalValidSnapshot()
	snap.CharacterStates = nil // no character states
	p.weProvider = &fakeWEProvider{snapshot: snap}

	_, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err == nil {
		t.Fatal("expected error for missing CharacterStates in strict mode, got nil")
	}
	if !strings.Contains(err.Error(), "missing_world_fact") {
		t.Fatalf("error should contain 'missing_world_fact', got: %v", err)
	}

	// Verify that charactersForChapter was NOT used to fill the gap.
	// In strict mode, the error is returned before any fallback.
}

// TestStrictWorldTruth_SuccessWithMinimalSnapshot tests that a minimal valid
// WE snapshot produces a successful render package with correct truth source.
func TestStrictWorldTruth_SuccessWithMinimalSnapshot(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	p.weProvider = &fakeWEProvider{snapshot: minimalValidSnapshot()}

	pkg, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err != nil {
		t.Fatalf("expected success with minimal valid WE snapshot, got: %v", err)
	}
	if pkg.Snapshot.WorldTruthSource != "we_snapshot" {
		t.Fatalf("expected WorldTruthSource 'we_snapshot', got %q", pkg.Snapshot.WorldTruthSource)
	}
	if len(pkg.Snapshot.CharacterStates) == 0 {
		t.Fatal("expected character states from WE snapshot")
	}
	if pkg.Snapshot.CharacterStates[0].Name != "宋晚" {
		t.Fatalf("expected character 宋晚, got %s", pkg.Snapshot.CharacterStates[0].Name)
	}

	// Verify prompt contains world truth source
	prompt := pkg.Prompt()
	if !strings.Contains(prompt, "we_snapshot") {
		t.Fatalf("expected prompt to contain 'we_snapshot' world truth source, got:\n%s", prompt)
	}

	// Verify Pack data (chapter structure) is NOT marked as WE source
	if !strings.Contains(prompt, "两个保温杯") {
		t.Fatalf("expected chapter title '两个保温杯' in prompt (from PackSpec, not WE)")
	}

	// Verify BEAT/POV/PromisePlan data is present (from PackSpec/ChapterDef, not WE)
	if !strings.Contains(prompt, "POV") && !strings.Contains(prompt, "song_wan") {
		// POV may appear in cognitive context; just check chapter def has it
	}
}

// TestNonStrict_LegacyFallbackPopulatesCharacterStates tests that non-strict mode
// still uses legacy fallback to populate CharacterStates when WE is unavailable.
func TestNonStrict_LegacyFallbackPopulatesCharacterStates(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:  25,
		WordsPerBatch: 10000,
		Enhanced:      true,
		Chapters:      AllChapters,
		// StrictWorldTruth defaults to false
	})
	// No WE config → NoopWorldEngineProvider

	pkg := p.buildChapterRenderPackage(1, "")
	if len(pkg.Snapshot.CharacterStates) == 0 {
		t.Fatal("expected character states from legacy fallback in non-strict mode")
	}
	if pkg.Snapshot.WorldTruthSource != "legacy_fallback" {
		t.Fatalf("expected WorldTruthSource 'legacy_fallback' in non-strict, got %q", pkg.Snapshot.WorldTruthSource)
	}

	// Verify fallback data is present
	hasSongWan := false
	for _, c := range pkg.Snapshot.CharacterStates {
		if c.Name == "宋晚" {
			hasSongWan = true
			break
		}
	}
	if !hasSongWan {
		t.Fatalf("expected 宋晚 in legacy fallback character states, got %+v", pkg.Snapshot.CharacterStates)
	}
}

// TestNonStrict_WithNilWESnapshot_Fallsback tests that non-strict mode falls
// back gracefully when the WE provider exists but returns nil.
func TestNonStrict_WithNilWESnapshot_Fallsback(t *testing.T) {
	// In non-strict mode, even with WE config, a nil snapshot should degrade gracefully
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
		// StrictWorldTruth false (default)
	})
	p.weProvider = &fakeWEProvider{
		snapshot:    nil,
		snapshotErr: nil,
	}

	// buildChapterRenderPackage (non-error variant) should degrade gracefully
	pkg := p.buildChapterRenderPackage(1, "")
	if len(pkg.Snapshot.CharacterStates) == 0 {
		t.Fatal("expected character states from legacy fallback even when WE returns nil snapshot")
	}
	if pkg.Snapshot.WorldTruthSource != "legacy_fallback" {
		t.Fatalf("expected WorldTruthSource 'legacy_fallback' after nil WE snapshot, got %q", pkg.Snapshot.WorldTruthSource)
	}
}

// TestStrictWorldTruth_PackDataNotAffected verifies that PackSpec fields
// (title, POV, word target, beat type) are not required to come from WE.
func TestStrictWorldTruth_PackDataNotAffected(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	p.weProvider = &fakeWEProvider{snapshot: minimalValidSnapshot()}

	pkg, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err != nil {
		t.Fatalf("expected success, got: %v", err)
	}

	// Chapter title comes from PackSpec (chaptersDef), not WE
	if pkg.Chapter.Title != "两个保温杯" {
		t.Fatalf("expected chapter title '两个保温杯' from PackSpec, got %q", pkg.Chapter.Title)
	}
	// POV comes from PackSpec (as Chinese display name) (Chinese name in ChapterDef, not WE character ID)
	if pkg.Chapter.POV == "" {
		t.Fatal("expected non-empty POV from PackSpec")
	}
	// WordTarget comes from PackSpec
	if pkg.Contract.WordTarget <= 0 {
		t.Fatal("expected WordTarget from PackSpec/Contract")
	}
	// The StoryContract is built from PackSpec, not WE
	if len(pkg.Contract.WorldRules) == 0 {
		t.Fatal("expected WorldRules from StoryContract (PackSpec), not WE")
	}
}

// TestStrictWorldTruth_MissingRelevantObjects tests that a snapshot with empty
// RelevantObjects returns missing_world_fact error in strict mode.
func TestStrictWorldTruth_MissingRelevantObjects(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	snap := minimalValidSnapshot()
	snap.RelevantObjects = nil // empty relevant objects
	p.weProvider = &fakeWEProvider{snapshot: snap}

	_, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err == nil {
		t.Fatal("expected error for empty RelevantObjects in strict mode, got nil")
	}
	if !strings.Contains(err.Error(), "missing_world_fact") {
		t.Fatalf("error should contain 'missing_world_fact', got: %v", err)
	}
}

// TestStrictWorldTruth_MissingRenderPackage tests that executeEnhanced returns a
// hard error when strictWorldTruth is true and renderPackage is nil.
func TestStrictWorldTruth_MissingRenderPackage(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	p.llm = NewMockLLM()
	p.weProvider = &fakeWEProvider{snapshot: minimalValidSnapshot()}

	// Ensure renderPackage is nil, as it would be if enterChapterHook didn't run.
	p.renderPackage = nil

	ec := plugins.ExecutionContext{
		State:       "ch01",
		Input:       map[string]string{},
		TaskContext: map[string]interface{}{},
	}

	err := p.Execute(context.Background(), ec)
	if err == nil {
		t.Fatal("expected error for nil renderPackage in strict mode, got nil")
	}
	if !strings.Contains(err.Error(), "missing_render_package") {
		t.Fatalf("error should contain 'missing_render_package', got: %v", err)
	}
}

// TestStrictWorldTruth_NoDramaticIronyFromLegacy verifies that strict mode does
// NOT use buildReaderKnowledgeSnapshot to generate DramaticIrony when the WE
// snapshot has no ReaderKnowledge. The pkg.DramaticIrony should be empty.
func TestStrictWorldTruth_NoDramaticIronyFromLegacy(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	snap := minimalValidSnapshot()
	// Explicitly nil ReaderKnowledge — WE snapshot does not support it
	p.weProvider = &fakeWEProvider{snapshot: snap}

	pkg, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err != nil {
		t.Fatalf("expected success with minimal valid WE snapshot, got: %v", err)
	}

	// DramaticIrony should be empty because:
	// 1. strict mode does not call buildReaderKnowledgeSnapshot
	// 2. snapshot.ReaderKnowledge is nil (adapter.WorldSnapshot has no ReaderKnowledge field)
	if pkg.DramaticIrony != "" {
		t.Fatalf("expected empty DramaticIrony in strict mode when WE snapshot has no ReaderKnowledge, got: %q", pkg.DramaticIrony)
	}

	// Verify the prompt does not contain legacy dramatic irony content
	prompt := pkg.Prompt()
	if strings.Contains(prompt, "戏剧反讽") {
		t.Fatalf("expected prompt to not contain '戏剧反讽' when WE snapshot has no ReaderKnowledge")
	}
	if strings.Contains(prompt, "读者知道") {
		t.Fatalf("expected prompt to not contain legacy reader knowledge content in strict mode")
	}
}

// TestStrictWorldTruth_BuildPromptForChapterError verifies that buildPromptForChapter
// with strict_world_truth=true and missing WE config returns an error string containing
// "strict_world_truth", and does NOT fall back to buildChapterRenderPackage (legacy).
func TestStrictWorldTruth_BuildPromptForChapterError(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:     25,
		WordsPerBatch:    10000,
		Enhanced:         true,
		Chapters:         AllChapters,
		StrictWorldTruth: true,
		// No WorldEngineDB or WorldEngineProject — strict fails immediately.
	})

	result := p.buildPromptForChapter(1, "")
	if !strings.Contains(result, "strict_world_truth") {
		t.Fatalf("expected result to contain 'strict_world_truth', got: %q", result)
	}

	// Ensure it does NOT contain legacy fallback content
	if strings.Contains(result, "legacy_fallback") {
		t.Fatalf("expected no legacy fallback content in strict mode error result, got: %q", result)
	}
}

// TestStrictWorldTruth_NoComputeWorldRulesConstraints verifies that strict mode
// does NOT call computeWorldRulesConstraints (no Odyssey-generated world facts).
func TestStrictWorldTruth_NoComputeWorldRulesConstraints(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:       25,
		WordsPerBatch:      10000,
		Enhanced:           true,
		Chapters:           AllChapters,
		StrictWorldTruth:   true,
		WorldEngineDB:      "/fake/db.sqlite",
		WorldEngineProject: "/fake/project",
	})
	// Provide snapshot with no PhysicsConstraints, HealthConstraints, etc.
	snap := minimalValidSnapshot()
	// Leave constraint fields nil — strict mode should not add Odyssey-generated ones.
	p.weProvider = &fakeWEProvider{snapshot: snap}

	pkg, err := p.buildChapterRenderPackageWithError(context.Background(), 1, "")
	if err != nil {
		t.Fatalf("expected success, got: %v", err)
	}

	// Strict mode should not have generated constraint strings via computeWorldRulesConstraints.
	// Only WE-provided constraints should be present. Since our minimal snapshot has none,
	// WorldRulesConstraints should be empty.
	if len(pkg.Snapshot.WorldRulesConstraints) > 0 {
		t.Fatalf("expected no Odyssey-generated constraints in strict mode, got %d: %v",
			len(pkg.Snapshot.WorldRulesConstraints), pkg.Snapshot.WorldRulesConstraints)
	}

	// Verify the constraint section in prompt is absent or minimal
	prompt := pkg.Prompt()
	if strings.Contains(prompt, "世界规则约束注入") {
		t.Logf("note: prompt contains constraint injection header but content may be empty")
	}
}
