package mediapack_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/mediapack"
)

func TestOutlinePack_NameAndVersion(t *testing.T) {
	p := mediapack.NewOutlinePack("outline-pack", "0.1.0")
	if p.Name() != "outline-pack" {
		t.Fatalf("expected name 'outline-pack', got %q", p.Name())
	}
	if p.Version() != "0.1.0" {
		t.Fatalf("expected version '0.1.0', got %q", p.Version())
	}
}

func TestOutlinePack_FetchData_DefaultMock(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	source := mediapack.DataSource{
		ID:   "test-source",
		Kind: "mock",
	}
	items, err := p.FetchData(ctx, source)
	if err != nil {
		t.Fatalf("FetchData: unexpected error: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("expected non-empty data items")
	}

	// Should contain both events and summaries.
	hasEvent := false
	hasSummary := false
	for _, item := range items {
		var payload struct {
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal(item.Payload, &payload); err != nil {
			continue
		}
		switch payload.Kind {
		case "event":
			hasEvent = true
		case "summary":
			hasSummary = true
		}
	}
	if !hasEvent {
		t.Error("expected at least one event item")
	}
	if !hasSummary {
		t.Error("expected at least one summary item")
	}
}

func TestOutlinePack_FetchData_CustomFetcher(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	customItems := []mediapack.DataItem{
		{
			SourceID:    "custom/1",
			Payload:     []byte(`{"kind":"custom","value":42}`),
			ContentType: "application/json",
			FetchedAt:   time.Now(),
		},
	}
	p.WithFetcher(func(_ context.Context, _ mediapack.DataSource) ([]mediapack.DataItem, error) {
		return customItems, nil
	})

	items, err := p.FetchData(ctx, mediapack.DataSource{ID: "any"})
	if err != nil {
		t.Fatalf("FetchData: unexpected error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].SourceID != "custom/1" {
		t.Fatalf("expected SourceID 'custom/1', got %q", items[0].SourceID)
	}
}

func TestOutlinePack_Render_ProducesArtifact(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("outline-pack", "0.1.0")

	items := []mediapack.DataItem{
		{
			SourceID:    "s/event-1",
			Payload:     []byte(`{"kind":"event","name":"start","description":"It begins."}`),
			ContentType: "application/json",
			FetchedAt:   time.Now(),
		},
		{
			SourceID:    "s/summary-1",
			Payload:     []byte(`{"kind":"summary","arc":"Three acts."}`),
			ContentType: "application/json",
			FetchedAt:   time.Now(),
		},
	}

	artifact, err := p.Render(ctx, items)
	if err != nil {
		t.Fatalf("Render: unexpected error: %v", err)
	}

	if artifact.Kind != "outline" {
		t.Fatalf("expected artifact kind 'outline', got %q", artifact.Kind)
	}
	if artifact.ContentType != "text/markdown" {
		t.Fatalf("expected ContentType 'text/markdown', got %q", artifact.ContentType)
	}
	if artifact.Version != 1 {
		t.Fatalf("expected version 1, got %d", artifact.Version)
	}
	if len(artifact.Content) == 0 {
		t.Fatal("expected non-empty artifact content")
	}

	content := string(artifact.Content)
	if !strings.Contains(content, "# Outline") {
		t.Error("expected content to contain '# Outline' heading")
	}
	if !strings.Contains(content, "outline-pack") {
		t.Error("expected content to contain pack name")
	}

	// Metadata
	if artifact.Metadata["event_count"] != "1" {
		t.Errorf("expected event_count=1, got %q", artifact.Metadata["event_count"])
	}
	if artifact.Metadata["summary_count"] != "1" {
		t.Errorf("expected summary_count=1, got %q", artifact.Metadata["summary_count"])
	}
}

func TestOutlinePack_Render_EmptyItems(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	_, err := p.Render(ctx, nil)
	if err == nil {
		t.Fatal("expected error for empty items")
	}
}

func TestOutlinePack_QualityChecks_Pass(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	artifact := mediapack.Artifact{
		ID:      "a1",
		Kind:    "outline",
		Version: 1,
		Content: []byte("# Outline\n\nThis is a well-formed outline with sufficient length to pass all quality checks.\n\nIt has multiple sections and enough detail to satisfy the minimum length requirement."),
	}

	findings, err := p.QualityChecks(ctx, artifact)
	if err != nil {
		t.Fatalf("QualityChecks: unexpected error: %v", err)
	}
	if len(findings) != 0 {
		t.Fatalf("expected 0 findings, got %d: %+v", len(findings), findings)
	}
}

func TestOutlinePack_QualityChecks_EmptyContent(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	artifact := mediapack.Artifact{
		ID:      "a2",
		Kind:    "outline",
		Version: 1,
		Content: []byte(""),
	}

	findings, err := p.QualityChecks(ctx, artifact)
	if err != nil {
		t.Fatalf("QualityChecks: unexpected error: %v", err)
	}

	hasEmpty := false
	for _, f := range findings {
		if f.CheckName == "non-empty" {
			hasEmpty = true
			if f.Severity != mediapack.SeverityError {
				t.Errorf("expected SeverityError for empty content, got %v", f.Severity)
			}
		}
	}
	if !hasEmpty {
		t.Error("expected 'non-empty' finding for empty content")
	}
}

func TestOutlinePack_QualityChecks_MissingHeading(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	artifact := mediapack.Artifact{
		ID:      "a3",
		Kind:    "outline",
		Version: 1,
		Content: []byte("This content has no markdown heading at all, just plain text that is long enough to pass the length check."),
	}

	findings, err := p.QualityChecks(ctx, artifact)
	if err != nil {
		t.Fatalf("QualityChecks: unexpected error: %v", err)
	}

	hasHeading := false
	for _, f := range findings {
		if f.CheckName == "has-heading" {
			hasHeading = true
		}
	}
	if !hasHeading {
		t.Error("expected 'has-heading' finding for content without heading")
	}
}

func TestOutlinePack_QualityChecks_TooShort(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	artifact := mediapack.Artifact{
		ID:      "a4",
		Kind:    "outline",
		Version: 1,
		Content: []byte("# Hi"),
	}

	findings, err := p.QualityChecks(ctx, artifact)
	if err != nil {
		t.Fatalf("QualityChecks: unexpected error: %v", err)
	}

	hasShort := false
	for _, f := range findings {
		if f.CheckName == "min-length" {
			hasShort = true
		}
	}
	if !hasShort {
		t.Error("expected 'min-length' finding for short content")
	}
}

func TestOutlinePack_RevisionHandlers(t *testing.T) {
	p := mediapack.NewOutlinePack("test", "0.1.0")
	handlers := p.RevisionHandlers()

	if len(handlers) == 0 {
		t.Fatal("expected at least one revision handler")
	}

	names := make(map[string]bool)
	for _, h := range handlers {
		if h.Name == "" {
			t.Error("revision handler has empty name")
		}
		if h.Action == "" {
			t.Errorf("revision handler %q has empty action", h.Name)
		}
		if h.Apply == nil {
			t.Errorf("revision handler %q has nil Apply func", h.Name)
		}
		names[h.Name] = true
	}

	if !names["append-missing-heading"] {
		t.Error("expected 'append-missing-heading' handler")
	}
	if !names["pad-short-content"] {
		t.Error("expected 'pad-short-content' handler")
	}
}

func TestOutlinePack_RevisionHandler_AppendHeading(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	handlers := p.RevisionHandlers()
	var headingHandler mediapack.RevisionHandler
	for _, h := range handlers {
		if h.Name == "append-missing-heading" {
			headingHandler = h
			break
		}
	}

	artifact := mediapack.Artifact{
		ID:      "rev1",
		Kind:    "outline",
		Version: 1,
		Content: []byte("plain content without heading"),
	}

	findings := []mediapack.QualityFinding{
		{ID: "f1", CheckName: "has-heading", Severity: mediapack.SeverityWarning, Message: "no heading"},
	}

	revised, err := headingHandler.Apply(ctx, artifact, findings)
	if err != nil {
		t.Fatalf("Apply: unexpected error: %v", err)
	}
	if revised.Version != 2 {
		t.Fatalf("expected version 2, got %d", revised.Version)
	}
	if !strings.Contains(string(revised.Content), "# Outline (revised)") {
		t.Error("expected revised content to contain '# Outline (revised)' heading")
	}
}

func TestOutlinePack_RevisionHandler_NoMatchingFindings(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	handlers := p.RevisionHandlers()
	var headingHandler mediapack.RevisionHandler
	for _, h := range handlers {
		if h.Name == "append-missing-heading" {
			headingHandler = h
			break
		}
	}

	original := mediapack.Artifact{
		ID:      "rev2",
		Kind:    "outline",
		Version: 1,
		Content: []byte("original content"),
	}

	// Findings that don't match the handler's concern.
	findings := []mediapack.QualityFinding{
		{ID: "f2", CheckName: "other-check", Severity: mediapack.SeverityInfo, Message: "something else"},
	}

	revised, err := headingHandler.Apply(ctx, original, findings)
	if err != nil {
		t.Fatalf("Apply: unexpected error: %v", err)
	}
	// Should return unchanged.
	if revised.Version != 1 {
		t.Fatalf("expected version unchanged (1), got %d", revised.Version)
	}
	if string(revised.Content) != "original content" {
		t.Fatalf("expected content unchanged, got %q", string(revised.Content))
	}
}

func TestOutlinePack_RevisionHandler_PadShortContent(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	handlers := p.RevisionHandlers()
	var padHandler mediapack.RevisionHandler
	for _, h := range handlers {
		if h.Name == "pad-short-content" {
			padHandler = h
			break
		}
	}

	artifact := mediapack.Artifact{
		ID:      "rev3",
		Kind:    "outline",
		Version: 1,
		Content: []byte("# Short"),
	}

	findings := []mediapack.QualityFinding{
		{ID: "f3", CheckName: "min-length", Severity: mediapack.SeverityWarning, Message: "too short"},
	}

	revised, err := padHandler.Apply(ctx, artifact, findings)
	if err != nil {
		t.Fatalf("Apply: unexpected error: %v", err)
	}
	if revised.Version != 2 {
		t.Fatalf("expected version 2, got %d", revised.Version)
	}
	if !strings.Contains(string(revised.Content), "<!-- padding") {
		t.Error("expected padded content to contain padding comment")
	}
}

func TestOutlinePack_ConvergenceCriteria(t *testing.T) {
	p := mediapack.NewOutlinePack("test", "0.1.0")
	cc := p.ConvergenceCriteria()

	if cc.MaxRounds != 3 {
		t.Errorf("expected MaxRounds=3, got %d", cc.MaxRounds)
	}
	if cc.MaxSeverity != mediapack.SeverityWarning {
		t.Errorf("expected MaxSeverity=warning, got %v", cc.MaxSeverity)
	}
	if cc.MinPassRate != 0.8 {
		t.Errorf("expected MinPassRate=0.8, got %f", cc.MinPassRate)
	}
}

func TestOutlinePack_FullPipeline(t *testing.T) {
	// End-to-end: fetch → render → quality check → revise if needed.
	ctx := context.Background()
	p := mediapack.NewOutlinePack("outline-pack", "0.1.0")

	// 1. Fetch
	source := mediapack.DataSource{ID: "pipeline-test", Kind: "mock"}
	items, err := p.FetchData(ctx, source)
	if err != nil {
		t.Fatalf("FetchData: %v", err)
	}

	// 2. Render
	artifact, err := p.Render(ctx, items)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	// 3. Quality check
	findings, err := p.QualityChecks(ctx, artifact)
	if err != nil {
		t.Fatalf("QualityChecks: %v", err)
	}

	// Mock data should produce passing content.
	if len(findings) != 0 {
		t.Logf("findings: %+v", findings)

		// 4. Revision loop
		cc := p.ConvergenceCriteria()
		handlers := p.RevisionHandlers()

		for round := 0; round < cc.MaxRounds && len(findings) > 0; round++ {
			for _, h := range handlers {
				var err error
				artifact, err = h.Apply(ctx, artifact, findings)
				if err != nil {
					t.Fatalf("revision handler %q: %v", h.Name, err)
				}
			}
			findings, err = p.QualityChecks(ctx, artifact)
			if err != nil {
				t.Fatalf("QualityChecks round %d: %v", round+1, err)
			}
		}
	}

	// After pipeline, artifact should be valid.
	if len(findings) > 0 {
		hasError := false
		for _, f := range findings {
			if f.Severity == mediapack.SeverityError {
				hasError = true
			}
		}
		if hasError {
			t.Errorf("artifact still has error-level findings after revision: %+v", findings)
		}
	}

	// Verify artifact has expected structure.
	content := string(artifact.Content)
	if !strings.Contains(content, "# Outline") {
		t.Error("final artifact missing '# Outline' heading")
	}
}

func TestMediaPack_InterfaceSatisfaction(t *testing.T) {
	// Compile-time check that OutlinePack satisfies MediaPack.
	var _ mediapack.MediaPack = mediapack.NewOutlinePack("test", "0.1.0")
}

func TestDataSource_JSONRoundTrip(t *testing.T) {
	original := mediapack.DataSource{
		ID:   "ds-1",
		Kind: "event-log",
		Labels: map[string]string{
			"env": "test",
		},
		RawConfig: []byte(`{"limit":100}`),
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var restored mediapack.DataSource
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if restored.ID != "ds-1" {
		t.Errorf("expected ID 'ds-1', got %q", restored.ID)
	}
	if restored.Kind != "event-log" {
		t.Errorf("expected Kind 'event-log', got %q", restored.Kind)
	}
	if restored.Labels["env"] != "test" {
		t.Errorf("expected label env=test, got %q", restored.Labels["env"])
	}
}

func TestArtifact_JSONRoundTrip(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	original := mediapack.Artifact{
		ID:          "art-1",
		Kind:        "outline",
		Version:     2,
		Content:     []byte("# Test Outline"),
		ContentType: "text/markdown",
		RenderedAt:  now,
		Metadata:    map[string]string{"author": "test"},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var restored mediapack.Artifact
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if restored.ID != "art-1" {
		t.Errorf("expected ID 'art-1', got %q", restored.ID)
	}
	if restored.Version != 2 {
		t.Errorf("expected version 2, got %d", restored.Version)
	}
	if restored.ContentType != "text/markdown" {
		t.Errorf("expected ContentType 'text/markdown', got %q", restored.ContentType)
	}
	if restored.Metadata["author"] != "test" {
		t.Errorf("expected metadata author=test, got %q", restored.Metadata["author"])
	}
}

func TestQualityFinding_SeverityValues(t *testing.T) {
	// Verify severity constants are distinct.
	if mediapack.SeverityInfo == mediapack.SeverityWarning {
		t.Error("SeverityInfo should differ from SeverityWarning")
	}
	if mediapack.SeverityWarning == mediapack.SeverityError {
		t.Error("SeverityWarning should differ from SeverityError")
	}
}

func TestRevisionAction_Values(t *testing.T) {
	// Verify action constants are distinct.
	actions := map[mediapack.RevisionAction]bool{
		mediapack.RevisionActionRewrite: true,
		mediapack.RevisionActionAppend:  true,
		mediapack.RevisionActionReplace: true,
		mediapack.RevisionActionDelete:  true,
	}
	if len(actions) != 4 {
		t.Errorf("expected 4 distinct revision actions, got %d", len(actions))
	}
}

func TestConvergenceCriteria_Defaults(t *testing.T) {
	cc := mediapack.ConvergenceCriteria{
		MaxRounds:   5,
		MaxSeverity: mediapack.SeverityError,
		MinPassRate: 0.95,
	}
	if cc.MaxRounds != 5 {
		t.Errorf("expected MaxRounds=5, got %d", cc.MaxRounds)
	}
}

func TestOutlinePack_FetchData_PreservesSourceID(t *testing.T) {
	ctx := context.Background()
	p := mediapack.NewOutlinePack("test", "0.1.0")

	source := mediapack.DataSource{ID: "my-source", Kind: "mock"}
	items, err := p.FetchData(ctx, source)
	if err != nil {
		t.Fatalf("FetchData: %v", err)
	}

	for _, item := range items {
		if !strings.HasPrefix(item.SourceID, "my-source/") {
			t.Errorf("expected SourceID to start with 'my-source/', got %q", item.SourceID)
		}
		if item.FetchedAt.IsZero() {
			t.Error("expected non-zero FetchedAt")
		}
	}
}
