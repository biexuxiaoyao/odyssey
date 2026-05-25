package pack_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/pack"
	"github.com/odyssey-ai/odyssey/internal/plugins"
)

// === Test Helpers ===

type testPlugin struct {
	id      string
	name    string
	version string
	desc    string
}

func newTestPlugin() *testPlugin {
	return &testPlugin{
		id:      "test.plugin",
		name:    "Test Plugin",
		version: "1.0.0",
		desc:    "A test plugin for pack tests",
	}
}

func (p *testPlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          p.id,
		Name:        p.name,
		Version:     p.version,
		Description: p.desc,
	}
}

func (p *testPlugin) Definition() fsm.Definition {
	return fsm.Definition{
		InitialState: "idle",
		States:       []string{"idle", "running", "done"},
		Transitions: []fsm.Transition{
			{From: "idle", To: "running"},
			{From: "running", To: "done"},
		},
		Version: "1.0.0",
	}
}

func (p *testPlugin) Execute(_ context.Context, _ plugins.ExecutionContext) error {
	return nil
}

// === PackManifest Tests ===

func TestPackManifest_Validate_Valid(t *testing.T) {
	m := pack.PackManifest{
		ID:      "test.pack",
		Name:    "Test Pack",
		Version: "0.1.0",
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("expected valid manifest, got: %v", err)
	}
}

func TestPackManifest_Validate_EmptyID(t *testing.T) {
	m := pack.PackManifest{
		ID:      "",
		Name:    "Test Pack",
		Version: "0.1.0",
	}
	if err := m.Validate(); err == nil {
		t.Fatal("expected error for empty ID")
	}
}

func TestPackManifest_Validate_EmptyName(t *testing.T) {
	m := pack.PackManifest{
		ID:      "test.pack",
		Name:    "",
		Version: "0.1.0",
	}
	if err := m.Validate(); err == nil {
		t.Fatal("expected error for empty name")
	}
}

func TestPackManifest_Validate_EmptyVersion(t *testing.T) {
	m := pack.PackManifest{
		ID:      "test.pack",
		Name:    "Test Pack",
		Version: "",
	}
	if err := m.Validate(); err == nil {
		t.Fatal("expected error for empty version")
	}
}

func TestPackManifest_DependencyIDs(t *testing.T) {
	m := pack.PackManifest{
		ID:      "test.pack",
		Name:    "Test Pack",
		Version: "1.0.0",
		Dependencies: []pack.PackDependency{
			{ID: "alpha", Version: "1.0.0", Required: true},
			{ID: "beta", Version: "2.0.0", Required: false},
		},
	}
	ids := m.DependencyIDs()
	if len(ids) != 2 {
		t.Fatalf("expected 2 dependency IDs, got %d", len(ids))
	}
	if ids[0] != "alpha" || ids[1] != "beta" {
		t.Fatalf("unexpected dependency IDs: %v", ids)
	}
}

func TestPackManifest_WithAllFields(t *testing.T) {
	m := pack.PackManifest{
		ID:          "example.novel-writer",
		Name:        "Novel Writer",
		Version:     "0.4.0",
		Description: "25-chapter novel generation plugin",
		Domain:      "novel",
		EntryPoints: []string{"draft"},
		Dependencies: []pack.PackDependency{
			{ID: "example.world-engine", Version: "0.2.0", Required: false},
		},
		MinHostVersion: "0.3.0",
		MaxHostVersion: "0.5.0",
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("expected valid manifest, got: %v", err)
	}
	if m.Domain != "novel" {
		t.Fatalf("expected domain 'novel', got %q", m.Domain)
	}
	if len(m.EntryPoints) != 1 || m.EntryPoints[0] != "draft" {
		t.Fatalf("unexpected entry points: %v", m.EntryPoints)
	}
	if m.MinHostVersion != "0.3.0" || m.MaxHostVersion != "0.5.0" {
		t.Fatalf("unexpected host version range: %s - %s", m.MinHostVersion, m.MaxHostVersion)
	}
}

// === PluginPack Shim Tests ===

func TestNewPluginPackShim(t *testing.T) {
	tp := newTestPlugin()
	p := pack.NewPluginPackShim(tp)

	if p == nil {
		t.Fatal("expected non-nil PluginPack")
	}

	m := p.Manifest()
	if m.ID != tp.id {
		t.Fatalf("expected ID %q, got %q", tp.id, m.ID)
	}
	if m.Name != tp.name {
		t.Fatalf("expected Name %q, got %q", tp.name, m.Name)
	}
	if m.Version != tp.version {
		t.Fatalf("expected Version %q, got %q", tp.version, m.Version)
	}
	if m.Description != tp.desc {
		t.Fatalf("expected Description %q, got %q", tp.desc, m.Description)
	}

	plugin := p.Plugin()
	if plugin == nil {
		t.Fatal("expected non-nil plugin from shim")
	}
	if plugin.Manifest().ID != tp.id {
		t.Fatalf("expected wrapped plugin ID %q, got %q", tp.id, plugin.Manifest().ID)
	}
}

func TestPluginPack_LifecycleHooks(t *testing.T) {
	ctx := context.Background()
	tp := newTestPlugin()
	p := pack.NewPluginPackShim(tp)

	if err := p.Init(ctx); err != nil {
		t.Fatalf("Init: unexpected error: %v", err)
	}
	if err := p.Validate(ctx); err != nil {
		t.Fatalf("Validate: unexpected error: %v", err)
	}
	if err := p.Activate(ctx); err != nil {
		t.Fatalf("Activate: unexpected error: %v", err)
	}
	if err := p.Deactivate(ctx); err != nil {
		t.Fatalf("Deactivate: unexpected error: %v", err)
	}
}

func TestNewPluginPack_WithCustomManifest(t *testing.T) {
	tp := newTestPlugin()
	customManifest := pack.PackManifest{
		ID:          "custom.pack",
		Name:        "Custom Pack",
		Version:     "2.0.0",
		Description: "Custom manifest override",
		Domain:      "test",
		EntryPoints: []string{"start"},
	}
	p := pack.NewPluginPack(tp, customManifest)

	m := p.Manifest()
	if m.ID != "custom.pack" {
		t.Fatalf("expected ID 'custom.pack', got %q", m.ID)
	}
	if m.Domain != "test" {
		t.Fatalf("expected domain 'test', got %q", m.Domain)
	}

	// Plugin() should still return the original
	plugin := p.Plugin()
	if plugin.Manifest().ID != tp.id {
		t.Fatalf("expected plugin ID %q, got %q", tp.id, plugin.Manifest().ID)
	}
}

func TestPluginPack_NilPlugin(t *testing.T) {
	// A PluginPack with nil plugin is valid (meta-pack scenario)
	m := pack.PackManifest{ID: "meta", Name: "Meta", Version: "1.0.0"}
	p := pack.NewPluginPack(nil, m)
	if p.Plugin() != nil {
		t.Fatal("expected nil plugin for meta-pack")
	}
	m2 := p.Manifest()
	if m2.ID != "meta" {
		t.Fatalf("expected ID 'meta', got %q", m2.ID)
	}
}

// === Registry Tests ===

func TestRegistry_RegisterAndLookup(t *testing.T) {
	reg := pack.NewRegistry()
	tp := newTestPlugin()
	p := pack.NewPluginPackShim(tp)

	if err := reg.Register(p); err != nil {
		t.Fatalf("Register: unexpected error: %v", err)
	}

	found := reg.Lookup(tp.id)
	if found == nil {
		t.Fatalf("Lookup(%q): expected non-nil", tp.id)
	}
	if found.Manifest().ID != tp.id {
		t.Fatalf("expected pack ID %q, got %q", tp.id, found.Manifest().ID)
	}
}

func TestRegistry_Register_Duplicate(t *testing.T) {
	reg := pack.NewRegistry()
	tp := newTestPlugin()
	p := pack.NewPluginPackShim(tp)

	if err := reg.Register(p); err != nil {
		t.Fatalf("first Register: unexpected error: %v", err)
	}

	// Second register with same plugin ID
	p2 := pack.NewPluginPackShim(tp)
	if err := reg.Register(p2); err == nil {
		t.Fatal("expected error for duplicate registration")
	}
}

func TestRegistry_Register_InvalidManifest(t *testing.T) {
	reg := pack.NewRegistry()
	m := pack.PackManifest{ID: ""} // invalid: empty ID
	p := pack.NewPluginPack(nil, m)

	if err := reg.Register(p); err == nil {
		t.Fatal("expected error for invalid manifest")
	}
}

func TestRegistry_Lookup_Missing(t *testing.T) {
	reg := pack.NewRegistry()
	found := reg.Lookup("nonexistent")
	if found != nil {
		t.Fatal("expected nil for missing pack")
	}
}

func TestRegistry_ListAndCount(t *testing.T) {
	reg := pack.NewRegistry()

	// Empty registry
	if count := reg.Count(); count != 0 {
		t.Fatalf("expected 0 packs, got %d", count)
	}
	if list := reg.List(); len(list) != 0 {
		t.Fatalf("expected empty list, got %d packs", len(list))
	}

	// Register two packs
	tp1 := newTestPlugin()
	reg.Register(pack.NewPluginPackShim(tp1))

	tp2 := &testPlugin{id: "test.plugin2", name: "Test Plugin 2", version: "0.2.0"}
	reg.Register(pack.NewPluginPackShim(tp2))

	if count := reg.Count(); count != 2 {
		t.Fatalf("expected 2 packs, got %d", count)
	}
	if list := reg.List(); len(list) != 2 {
		t.Fatalf("expected 2 packs in list, got %d", len(list))
	}
}

func TestRegistry_Remove(t *testing.T) {
	reg := pack.NewRegistry()
	tp := newTestPlugin()
	reg.Register(pack.NewPluginPackShim(tp))

	if found := reg.Lookup(tp.id); found == nil {
		t.Fatal("expected pack after register")
	}

	reg.Remove(tp.id)
	if found := reg.Lookup(tp.id); found != nil {
		t.Fatal("expected nil after remove")
	}

	// Remove nonexistent should not panic
	reg.Remove("nonexistent")
}

// === Loader Tests ===

func TestLoader_LoadManifest(t *testing.T) {
	reg := pack.NewRegistry()
	loader := pack.NewLoader(reg)
	tp := newTestPlugin()

	m := pack.PackManifest{
		ID:      "loaded.pack",
		Name:    "Loaded Pack",
		Version: "1.0.0",
		Domain:  "test",
	}
	p, err := loader.LoadManifest(m, tp)
	if err != nil {
		t.Fatalf("LoadManifest: unexpected error: %v", err)
	}
	if p == nil {
		t.Fatal("expected non-nil PluginPack")
	}

	// Check it was registered
	found := reg.Lookup("loaded.pack")
	if found == nil {
		t.Fatal("expected pack in registry after LoadManifest")
	}
	if found.Manifest().Domain != "test" {
		t.Fatalf("expected domain 'test', got %q", found.Manifest().Domain)
	}

	// Plugin should be the original
	if found.Plugin().Manifest().ID != tp.id {
		t.Fatalf("expected plugin ID %q, got %q", tp.id, found.Plugin().Manifest().ID)
	}
}

func TestLoader_LoadManifest_Invalid(t *testing.T) {
	reg := pack.NewRegistry()
	loader := pack.NewLoader(reg)

	m := pack.PackManifest{ID: "", Name: "Bad", Version: "1.0.0"}
	_, err := loader.LoadManifest(m, nil)
	if err == nil {
		t.Fatal("expected error for invalid manifest")
	}
}

func TestLoader_LoadManifestBytes(t *testing.T) {
	reg := pack.NewRegistry()
	loader := pack.NewLoader(reg)

	data := []byte(`{
		"id": "json.pack",
		"name": "JSON Pack",
		"version": "1.0.0",
		"domain": "test",
		"entry_points": ["begin"]
	}`)
	p, err := loader.LoadManifestBytes(data, nil)
	if err != nil {
		t.Fatalf("LoadManifestBytes: unexpected error: %v", err)
	}
	if p == nil {
		t.Fatal("expected non-nil pack")
	}

	m := p.Manifest()
	if m.ID != "json.pack" {
		t.Fatalf("expected ID 'json.pack', got %q", m.ID)
	}
	if len(m.EntryPoints) != 1 || m.EntryPoints[0] != "begin" {
		t.Fatalf("unexpected entry points: %v", m.EntryPoints)
	}

	// Registered in loader's registry
	found := reg.Lookup("json.pack")
	if found == nil {
		t.Fatal("expected pack in registry")
	}
}

func TestLoader_LoadManifestBytes_InvalidJSON(t *testing.T) {
	reg := pack.NewRegistry()
	loader := pack.NewLoader(reg)

	_, err := loader.LoadManifestBytes([]byte("{bad json}"), nil)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestLoader_LoadDirectory(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "pack.json")
	manifestContent := `{
		"id": "dir.pack",
		"name": "Directory Pack",
		"version": "0.5.0",
		"domain": "example",
		"description": "Loaded from a directory"
	}`
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("writing test pack.json: %v", err)
	}

	reg := pack.NewRegistry()
	loader := pack.NewLoader(reg)

	tp := newTestPlugin()
	p, err := loader.LoadDirectory(dir, tp)
	if err != nil {
		t.Fatalf("LoadDirectory: unexpected error: %v", err)
	}
	if p == nil {
		t.Fatal("expected non-nil pack")
	}

	m := p.Manifest()
	if m.ID != "dir.pack" {
		t.Fatalf("expected ID 'dir.pack', got %q", m.ID)
	}
	if m.Description != "Loaded from a directory" {
		t.Fatalf("unexpected description: %q", m.Description)
	}
	if m.Domain != "example" {
		t.Fatalf("unexpected domain: %q", m.Domain)
	}

	// Plugin reference preserved
	if p.Plugin().Manifest().ID != tp.id {
		t.Fatalf("expected plugin ID %q, got %q", tp.id, p.Plugin().Manifest().ID)
	}
}

func TestLoader_LoadDirectory_MissingFile(t *testing.T) {
	dir := t.TempDir() // empty directory
	reg := pack.NewRegistry()
	loader := pack.NewLoader(reg)

	_, err := loader.LoadDirectory(dir, nil)
	if err == nil {
		t.Fatal("expected error for missing pack.json")
	}
}

func TestLoader_LoadDirectory_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "pack.json")
	if err := os.WriteFile(manifestPath, []byte("{bad}"), 0644); err != nil {
		t.Fatalf("writing test pack.json: %v", err)
	}

	reg := pack.NewRegistry()
	loader := pack.NewLoader(reg)
	_, err := loader.LoadDirectory(dir, nil)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

// === LifecycleRunner Tests ===

type lifecycleRecorder struct {
	steps []string
}

type recordingPack struct {
	*pack.PluginPack
	recorder *lifecycleRecorder
}

func (p *recordingPack) Init(_ context.Context) error {
	p.recorder.steps = append(p.recorder.steps, "init")
	return nil
}

func (p *recordingPack) Validate(_ context.Context) error {
	p.recorder.steps = append(p.recorder.steps, "validate")
	return nil
}

func (p *recordingPack) Activate(_ context.Context) error {
	p.recorder.steps = append(p.recorder.steps, "activate")
	return nil
}

func (p *recordingPack) Deactivate(_ context.Context) error {
	p.recorder.steps = append(p.recorder.steps, "deactivate")
	return nil
}

func TestLifecycleRunner_RunAll(t *testing.T) {
	ctx := context.Background()
	rec := &lifecycleRecorder{}
	tp := newTestPlugin()
	m := pack.PackManifest{ID: "rec.pack", Name: "Rec Pack", Version: "1.0.0"}
	base := pack.NewPluginPack(tp, m)
	p := &recordingPack{PluginPack: base, recorder: rec}

	runner := pack.NewLifecycleRunner(p)
	if err := runner.RunAll(ctx); err != nil {
		t.Fatalf("RunAll: unexpected error: %v", err)
	}

	expected := []string{"init", "validate", "activate"}
	if len(rec.steps) != len(expected) {
		t.Fatalf("expected steps %v, got %v", expected, rec.steps)
	}
	for i, step := range rec.steps {
		if step != expected[i] {
			t.Fatalf("step %d: expected %q, got %q", i, expected[i], step)
		}
	}

	// State should be activated
	state := runner.State()
	if state.Stage != pack.StageActivated {
		t.Fatalf("expected StageActivated, got %v", state.Stage)
	}
	if state.Error != nil {
		t.Fatalf("expected no error, got: %v", state.Error)
	}
}

func TestLifecycleRunner_Shutdown(t *testing.T) {
	ctx := context.Background()
	rec := &lifecycleRecorder{}
	tp := newTestPlugin()
	m := pack.PackManifest{ID: "shutdown.pack", Name: "Shutdown Pack", Version: "1.0.0"}
	base := pack.NewPluginPack(tp, m)
	p := &recordingPack{PluginPack: base, recorder: rec}

	runner := pack.NewLifecycleRunner(p)
	_ = runner.RunAll(ctx)

	if err := runner.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: unexpected error: %v", err)
	}

	if len(rec.steps) < 4 || rec.steps[3] != "deactivate" {
		t.Fatalf("expected deactivate as last step, got %v", rec.steps)
	}
}

func TestLifecycleRunner_InitError(t *testing.T) {
	ctx := context.Background()
	tp := newTestPlugin()
	m := pack.PackManifest{ID: "fail.pack", Name: "Fail Pack", Version: "1.0.0"}

	p := &errorPack{
		PluginPack: pack.NewPluginPack(tp, m),
		failOn:     "init",
	}

	runner := pack.NewLifecycleRunner(p)
	err := runner.RunAll(ctx)
	if err == nil {
		t.Fatal("expected error from failing Init")
	}

	state := runner.State()
	if state.Error == nil {
		t.Fatal("expected state.Error to be set")
	}
}

type errorPack struct {
	*pack.PluginPack
	failOn string
}

func (p *errorPack) Init(_ context.Context) error {
	if p.failOn == "init" {
		return os.ErrInvalid
	}
	return nil
}

func (p *errorPack) Validate(_ context.Context) error {
	if p.failOn == "validate" {
		return os.ErrInvalid
	}
	return nil
}

func (p *errorPack) Activate(_ context.Context) error {
	if p.failOn == "activate" {
		return os.ErrInvalid
	}
	return nil
}

func (p *errorPack) Deactivate(_ context.Context) error {
	return nil
}

func TestLifecycleRunner_ValidateError(t *testing.T) {
	ctx := context.Background()
	tp := newTestPlugin()
	m := pack.PackManifest{ID: "fail2.pack", Name: "Fail2", Version: "1.0.0"}
	p := &errorPack{
		PluginPack: pack.NewPluginPack(tp, m),
		failOn:     "validate",
	}

	runner := pack.NewLifecycleRunner(p)
	err := runner.RunAll(ctx)
	if err == nil {
		t.Fatal("expected error from failing Validate")
	}
}

func TestLifecycleRunner_ActivateError(t *testing.T) {
	ctx := context.Background()
	tp := newTestPlugin()
	m := pack.PackManifest{ID: "fail3.pack", Name: "Fail3", Version: "1.0.0"}
	p := &errorPack{
		PluginPack: pack.NewPluginPack(tp, m),
		failOn:     "activate",
	}

	runner := pack.NewLifecycleRunner(p)
	err := runner.RunAll(ctx)
	if err == nil {
		t.Fatal("expected error from failing Activate")
	}
}

// === Integration: Shim + Registry + Plugin Registry Coexistence ===

func TestPack_PluginRegistry_Coexistence(t *testing.T) {
	// Verify that the global plugins.registry and a pack registry can
	// coexist — the pack system wraps plugins without replacing them.
	tp := newTestPlugin()

	// Register in global plugin registry (existing pattern)
	plugins.Register(tp)

	// Register in pack registry (new pattern)
	reg := pack.NewRegistry()
	pack.NewPluginPackShim(tp)
	if err := reg.Register(pack.NewPluginPackShim(tp)); err != nil {
		t.Fatalf("Register in pack registry: %v", err)
	}

	// Both registries should find their respective entries
	globalPlugin := plugins.Lookup(tp.id)
	if globalPlugin == nil {
		t.Fatal("expected plugin in global registry")
	}

	packEntry := reg.Lookup(tp.id)
	if packEntry == nil {
		t.Fatal("expected pack in pack registry")
	}

	// They reference the same underlying Plugin
	if packEntry.Plugin() != globalPlugin {
		t.Fatal("expected pack.Plugin() to match global plugin instance")
	}
}

// === Edge Cases ===

func TestRegistry_ThreadSafe(t *testing.T) {
	// Basic verification that the registry doesn't deadlock under
	// concurrent access (race detector exercise).
	reg := pack.NewRegistry()
	done := make(chan bool, 4)

	for i := 0; i < 4; i++ {
		go func(id string) {
			m := pack.PackManifest{ID: id, Name: id, Version: "1.0.0"}
			p := pack.NewPluginPack(nil, m)
			_ = reg.Register(p)
			_ = reg.Lookup(id)
			_ = reg.List()
			_ = reg.Count()
			done <- true
		}(string(rune('a' + i)))
	}

	for i := 0; i < 4; i++ {
		<-done
	}
}

func TestLoader_NilPlugin(t *testing.T) {
	// Loading a manifest without a Plugin is valid (meta-pack scenario)
	reg := pack.NewRegistry()
	loader := pack.NewLoader(reg)

	m := pack.PackManifest{ID: "meta.only", Name: "Meta Only", Version: "0.1.0"}
	p, err := loader.LoadManifest(m, nil)
	if err != nil {
		t.Fatalf("LoadManifest with nil plugin: %v", err)
	}
	if p.Plugin() != nil {
		t.Fatal("expected nil plugin for meta-pack")
	}
}

func TestActivatePack_Success(t *testing.T) {
	ctx := context.Background()
	tp := newTestPlugin()
	m := pack.PackManifest{ID: "activate-test", Name: "Activate Test", Version: "1.0.0"}
	p := pack.NewPluginPack(tp, m)

	runner, err := pack.ActivatePack(ctx, p)
	if err != nil {
		t.Fatalf("ActivatePack: unexpected error: %v", err)
	}
	if runner == nil {
		t.Fatal("expected non-nil LifecycleRunner")
	}

	if err := pack.DeactivatePack(ctx, runner); err != nil {
		t.Fatalf("DeactivatePack: unexpected error: %v", err)
	}
}

func TestRegistry_BidirectionalPackPluginLookup(t *testing.T) {
	reg := pack.NewRegistry()
	tp := newTestPlugin()
	p := pack.NewPluginPackShim(tp)
	if err := reg.Register(p); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if got := reg.LookupByPluginID(tp.id); got == nil || got.Manifest().ID != tp.id {
		t.Fatalf("LookupByPluginID(%q) = %#v", tp.id, got)
	}
	if got := reg.PluginForPack(tp.id); got == nil || got.Manifest().ID != tp.id {
		t.Fatalf("PluginForPack(%q) = %#v", tp.id, got)
	}
	reg.Remove(tp.id)
	if got := reg.LookupByPluginID(tp.id); got != nil {
		t.Fatalf("expected plugin index removed, got %#v", got)
	}
}

func TestRegistry_PreventsPluginWrappedByMultiplePacks(t *testing.T) {
	reg := pack.NewRegistry()
	tp := newTestPlugin()
	if err := reg.Register(pack.NewPluginPack(tp, pack.PackManifest{ID: "pack.one", Name: "One", Version: "1.0.0"})); err != nil {
		t.Fatalf("Register first pack: %v", err)
	}
	err := reg.Register(pack.NewPluginPack(tp, pack.PackManifest{ID: "pack.two", Name: "Two", Version: "1.0.0"}))
	if err == nil {
		t.Fatal("expected error when registering same plugin in a second pack")
	}
}

func TestReadManifestPath(t *testing.T) {
	dir := t.TempDir()
	content := []byte(`{"id":"path.pack","name":"Path Pack","version":"1.0.0"}`)
	if err := os.WriteFile(filepath.Join(dir, "pack.json"), content, 0644); err != nil {
		t.Fatal(err)
	}
	manifest, err := pack.ReadManifestPath(dir)
	if err != nil {
		t.Fatalf("ReadManifestPath(dir): %v", err)
	}
	if manifest.ID != "path.pack" {
		t.Fatalf("unexpected manifest: %#v", manifest)
	}
	manifest, err = pack.ReadManifestPath(filepath.Join(dir, "pack.json"))
	if err != nil {
		t.Fatalf("ReadManifestPath(file): %v", err)
	}
	if manifest.ID != "path.pack" {
		t.Fatalf("unexpected manifest: %#v", manifest)
	}
}

func TestResolveDependencies_NoDependenciesPreservesRegistryOrder(t *testing.T) {
	reg := pack.NewRegistry()
	packs := []pack.Pack{
		pack.NewPluginPack(nil, pack.PackManifest{ID: "alpha", Name: "Alpha", Version: "1.0.0"}),
		pack.NewPluginPack(nil, pack.PackManifest{ID: "beta", Name: "Beta", Version: "1.0.0"}),
		pack.NewPluginPack(nil, pack.PackManifest{ID: "gamma", Name: "Gamma", Version: "1.0.0"}),
	}
	for _, p := range packs {
		if err := reg.Register(p); err != nil {
			t.Fatalf("Register(%q): %v", p.Manifest().ID, err)
		}
	}

	listed := reg.List()
	resolved, err := pack.ResolveDependencies(reg)
	if err != nil {
		t.Fatalf("ResolveDependencies: unexpected error: %v", err)
	}
	if len(resolved) != len(listed) {
		t.Fatalf("expected %d packs, got %d", len(listed), len(resolved))
	}
	for i := range listed {
		if resolved[i].Manifest().ID != listed[i].Manifest().ID {
			t.Fatalf("expected registry order %v, got %v", packIDs(listed), packIDs(resolved))
		}
	}
}

func TestResolveDependencies_ChainDependencyTopologicalOrder(t *testing.T) {
	reg := pack.NewRegistry()
	packs := []pack.Pack{
		pack.NewPluginPack(nil, pack.PackManifest{
			ID:      "app",
			Name:    "App",
			Version: "1.0.0",
			Dependencies: []pack.PackDependency{
				{ID: "service", Version: "1.0.0", Required: true},
			},
		}),
		pack.NewPluginPack(nil, pack.PackManifest{
			ID:      "service",
			Name:    "Service",
			Version: "1.0.0",
			Dependencies: []pack.PackDependency{
				{ID: "base", Version: "1.0.0", Required: true},
			},
		}),
		pack.NewPluginPack(nil, pack.PackManifest{ID: "base", Name: "Base", Version: "1.0.0"}),
	}
	for _, p := range packs {
		if err := reg.Register(p); err != nil {
			t.Fatalf("Register(%q): %v", p.Manifest().ID, err)
		}
	}

	resolved, err := pack.ResolveDependencies(reg)
	if err != nil {
		t.Fatalf("ResolveDependencies: unexpected error: %v", err)
	}
	assertBefore(t, resolved, "base", "service")
	assertBefore(t, resolved, "service", "app")
}

func TestResolveDependencies_CycleReturnsError(t *testing.T) {
	reg := pack.NewRegistry()
	packs := []pack.Pack{
		pack.NewPluginPack(nil, pack.PackManifest{
			ID:      "alpha",
			Name:    "Alpha",
			Version: "1.0.0",
			Dependencies: []pack.PackDependency{
				{ID: "beta", Version: "1.0.0", Required: true},
			},
		}),
		pack.NewPluginPack(nil, pack.PackManifest{
			ID:      "beta",
			Name:    "Beta",
			Version: "1.0.0",
			Dependencies: []pack.PackDependency{
				{ID: "alpha", Version: "1.0.0", Required: true},
			},
		}),
	}
	for _, p := range packs {
		if err := reg.Register(p); err != nil {
			t.Fatalf("Register(%q): %v", p.Manifest().ID, err)
		}
	}

	if _, err := pack.ResolveDependencies(reg); err == nil {
		t.Fatal("expected cycle error")
	}
}

func TestResolveDependencies_SelfDependencyReturnsCycleError(t *testing.T) {
	reg := pack.NewRegistry()
	p := pack.NewPluginPack(nil, pack.PackManifest{
		ID:      "self",
		Name:    "Self",
		Version: "1.0.0",
		Dependencies: []pack.PackDependency{
			{ID: "self", Version: "1.0.0", Required: true},
		},
	})
	if err := reg.Register(p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if _, err := pack.ResolveDependencies(reg); err == nil {
		t.Fatal("expected self-dependency cycle error")
	}
}

func TestDependencyResolve_MissingRequiredReturnsError(t *testing.T) {
	reg := pack.NewRegistry()
	p := pack.NewPluginPack(nil, pack.PackManifest{
		ID:      "app",
		Name:    "App",
		Version: "1.0.0",
		Dependencies: []pack.PackDependency{
			{ID: "missing", Version: "1.0.0", Required: true},
		},
	})
	if err := reg.Register(p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if _, err := pack.ResolveDependencies(reg); err == nil {
		t.Fatal("expected missing required dependency error")
	}
}

func packIDs(packs []pack.Pack) []string {
	ids := make([]string, len(packs))
	for i, p := range packs {
		ids[i] = p.Manifest().ID
	}
	return ids
}

func assertBefore(t *testing.T, packs []pack.Pack, beforeID, afterID string) {
	t.Helper()
	beforeIndex := -1
	afterIndex := -1
	for i, p := range packs {
		switch p.Manifest().ID {
		case beforeID:
			beforeIndex = i
		case afterID:
			afterIndex = i
		}
	}
	if beforeIndex == -1 || afterIndex == -1 {
		t.Fatalf("expected both %q and %q in resolved packs: %v", beforeID, afterID, packIDs(packs))
	}
	if beforeIndex >= afterIndex {
		t.Fatalf("expected %q before %q, got %v", beforeID, afterID, packIDs(packs))
	}
}
