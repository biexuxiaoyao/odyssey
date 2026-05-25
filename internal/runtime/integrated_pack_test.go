package runtime

import (
	"context"
	"errors"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/pack"
	"github.com/odyssey-ai/odyssey/internal/plugins"
)

type runtimePackPlugin struct {
	id string
}

func (p *runtimePackPlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: p.id, Name: p.id, Version: "1.0.0"}
}

func (p *runtimePackPlugin) Definition() fsm.Definition {
	return fsm.Definition{
		InitialState: "start",
		States:       []string{"start", "done"},
		Transitions:  []fsm.Transition{{From: "start", To: "done"}},
		Version:      "1.0.0",
	}
}

func (p *runtimePackPlugin) Execute(context.Context, plugins.ExecutionContext) error { return nil }

type runtimeLifecyclePack struct {
	*pack.PluginPack
	initCount       int
	validateCount   int
	activateCount   int
	deactivateCount int
	failOn          string
}

func newRuntimeLifecyclePack(id string) *runtimeLifecyclePack {
	plugin := &runtimePackPlugin{id: id + ".plugin"}
	manifest := pack.PackManifest{ID: id, Name: id, Version: "1.0.0"}
	return &runtimeLifecyclePack{PluginPack: pack.NewPluginPack(plugin, manifest)}
}

func (p *runtimeLifecyclePack) Init(context.Context) error {
	p.initCount++
	if p.failOn == "init" {
		return errors.New("init failed")
	}
	return nil
}

func (p *runtimeLifecyclePack) Validate(context.Context) error {
	p.validateCount++
	if p.failOn == "validate" {
		return errors.New("validate failed")
	}
	return nil
}

func (p *runtimeLifecyclePack) Activate(context.Context) error {
	p.activateCount++
	if p.failOn == "activate" {
		return errors.New("activate failed")
	}
	return nil
}

func (p *runtimeLifecyclePack) Deactivate(context.Context) error {
	p.deactivateCount++
	if p.failOn == "deactivate" {
		return errors.New("deactivate failed")
	}
	return nil
}

func TestIntegratedRuntimeLoadPacksActivatesRegisteredPacks(t *testing.T) {
	reg := pack.NewRegistry()
	p := newRuntimeLifecyclePack("runtime.good")
	if err := reg.Register(p); err != nil {
		t.Fatal(err)
	}
	rt := &IntegratedRuntime{
		packRegistry: reg,
		activePacks:  make(map[string]*pack.LifecycleRunner),
		failedPacks:  make(map[string]error),
	}
	rt.loadPacks(context.Background())
	if p.initCount != 1 || p.validateCount != 1 || p.activateCount != 1 {
		t.Fatalf("expected lifecycle init/validate/activate once, got %d/%d/%d", p.initCount, p.validateCount, p.activateCount)
	}
	if rt.activePacks["runtime.good"] == nil {
		t.Fatal("expected pack to be active")
	}
	if len(rt.failedPacks) != 0 {
		t.Fatalf("expected no failed packs, got %v", rt.failedPacks)
	}
}

func TestIntegratedRuntimeLoadPacksIsolatesFailures(t *testing.T) {
	reg := pack.NewRegistry()
	good := newRuntimeLifecyclePack("runtime.good")
	bad := newRuntimeLifecyclePack("runtime.bad")
	bad.failOn = "validate"
	for _, p := range []pack.Pack{good, bad} {
		if err := reg.Register(p); err != nil {
			t.Fatal(err)
		}
	}
	rt := &IntegratedRuntime{
		packRegistry: reg,
		activePacks:  make(map[string]*pack.LifecycleRunner),
		failedPacks:  make(map[string]error),
	}
	rt.loadPacks(context.Background())
	if rt.activePacks["runtime.good"] == nil {
		t.Fatal("expected good pack to activate despite bad pack failure")
	}
	if rt.activePacks["runtime.bad"] != nil {
		t.Fatal("expected bad pack not to be active")
	}
	if rt.failedPacks["runtime.bad"] == nil {
		t.Fatal("expected failed pack error recorded")
	}
}

func TestIntegratedRuntimeShutdownDeactivatesActivePacks(t *testing.T) {
	reg := pack.NewRegistry()
	p := newRuntimeLifecyclePack("runtime.shutdown")
	if err := reg.Register(p); err != nil {
		t.Fatal(err)
	}
	rt := &IntegratedRuntime{
		packRegistry: reg,
		activePacks:  make(map[string]*pack.LifecycleRunner),
		failedPacks:  make(map[string]error),
	}
	rt.loadPacks(context.Background())
	rt.Shutdown(context.Background())
	if p.deactivateCount != 1 {
		t.Fatalf("expected one deactivate call, got %d", p.deactivateCount)
	}
	if len(rt.activePacks) != 0 {
		t.Fatalf("expected active packs cleared, got %d", len(rt.activePacks))
	}
}

func TestIntegratedRuntimePackPluginBidirectionalLookup(t *testing.T) {
	reg := pack.NewRegistry()
	p := newRuntimeLifecyclePack("runtime.lookup")
	if err := reg.Register(p); err != nil {
		t.Fatal(err)
	}
	rt := &IntegratedRuntime{packRegistry: reg}
	if got := rt.Pack("runtime.lookup"); got == nil || got.Manifest().ID != "runtime.lookup" {
		t.Fatalf("Pack lookup failed: %#v", got)
	}
	if got := rt.PackForPlugin("runtime.lookup.plugin"); got == nil || got.Manifest().ID != "runtime.lookup" {
		t.Fatalf("PackForPlugin lookup failed: %#v", got)
	}
	if got := rt.PluginForPack("runtime.lookup"); got == nil || got.Manifest().ID != "runtime.lookup.plugin" {
		t.Fatalf("PluginForPack lookup failed: %#v", got)
	}
}
