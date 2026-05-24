package noveldomain

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// WriteAestheticArtifactFiles writes the four P5 aesthetic artifact files
// directly to <dir>/quality/. This is a standalone writer for the CLI tool;
// the Plugin method storeAestheticArtifacts writes via the artifact store.
func WriteAestheticArtifactFiles(dir string, bundle *AestheticArtifactBundle) error {
	if bundle == nil {
		return nil
	}

	qualityDir := filepath.Join(dir, "quality")
	if err := os.MkdirAll(qualityDir, 0755); err != nil {
		return fmt.Errorf("mkdir quality: %w", err)
	}

	files := []struct {
		name string
		data interface{}
	}{
		{"aesthetic_contract.json", bundle.Contract},
		{"aesthetic_reviews.json", bundle.Reviews},
		{"aesthetic_revision_tasks.json", bundle.RevisionTasks},
		{"aesthetic_evidence_refs.json", bundle.EvidenceRefs},
	}

	for _, f := range files {
		data, err := json.MarshalIndent(f.data, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal %s: %w", f.name, err)
		}
		path := filepath.Join(qualityDir, f.name)
		if err := os.WriteFile(path, data, 0644); err != nil {
			return fmt.Errorf("write %s: %w", f.name, err)
		}
	}

	return nil
}
