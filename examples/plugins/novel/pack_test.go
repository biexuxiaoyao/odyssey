package novel

import (
	"path/filepath"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/pack"
)

func TestNovelPackManifestSample(t *testing.T) {
	manifest, err := pack.ReadManifestPath(filepath.Join(".", "pack.json"))
	if err != nil {
		t.Fatal(err)
	}
	plugin := NewPlugin()
	pluginManifest := plugin.Manifest()
	if manifest.ID != pluginManifest.ID {
		t.Fatalf("expected pack ID %q to match plugin ID %q", manifest.ID, pluginManifest.ID)
	}
	if manifest.Name != pluginManifest.Name {
		t.Fatalf("expected pack name %q to match plugin name %q", manifest.Name, pluginManifest.Name)
	}
	if manifest.Version != pluginManifest.Version {
		t.Fatalf("expected pack version %q to match plugin version %q", manifest.Version, pluginManifest.Version)
	}
	if manifest.Domain != "novel" {
		t.Fatalf("expected novel domain, got %q", manifest.Domain)
	}
	if len(manifest.EntryPoints) != 1 || manifest.EntryPoints[0] != "outline" {
		t.Fatalf("unexpected entry points: %v", manifest.EntryPoints)
	}
}
