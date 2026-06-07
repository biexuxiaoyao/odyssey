package noveldomain

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ChapterMeta is written alongside every chNN.txt as chNN.meta.json.
type ChapterMeta struct {
	Chapter       int    `json:"chapter"`
	Title         string `json:"title"`
	TaskID        string `json:"task_id"`
	LLMBackend    string `json:"llm_backend"`
	Source        string `json:"source"`
	InputHash     string `json:"input_hash"`
	WrittenAt     string `json:"written_at"`
	RevisionRound int    `json:"revision_round"`
	GeneratedBy   string `json:"generated_by"`
}

const (
	SourceRuntimeGenerate = "runtime_generate"
	SourceRevisionDirect  = "revision_direct_apply"
	SourceFileLLMSource   = "file_llm_source"
	SourceManualUnknown   = "manual_unknown"
)

// hashText returns the SHA-256 hex digest of text.
func hashText(text string) string {
	h := sha256.Sum256([]byte(text))
	return fmt.Sprintf("%x", h[:16])
}

// WriteChapterWithMeta writes chapter text to chNN.txt and metadata to
// chNN.meta.json in the same directory.
func WriteChapterWithMeta(
	dir string,
	chNum int,
	title string,
	text string,
	source string,
	taskID string,
	llmBackend string,
	revisionRound int,
) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}

	// Write chNN.txt
	txtPath := filepath.Join(dir, fmt.Sprintf("ch%02d.txt", chNum))
	if err := os.WriteFile(txtPath, []byte(text), 0644); err != nil {
		return fmt.Errorf("write %s: %w", txtPath, err)
	}

	// Write chNN.meta.json
	meta := ChapterMeta{
		Chapter:       chNum,
		Title:         title,
		TaskID:        taskID,
		LLMBackend:    llmBackend,
		Source:        source,
		InputHash:     hashText(text),
		WrittenAt:     time.Now().UTC().Format(time.RFC3339),
		RevisionRound: revisionRound,
		GeneratedBy:   "odyssey-novel-generate",
	}
	metaPath := filepath.Join(dir, fmt.Sprintf("ch%02d.meta.json", chNum))
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal meta for ch%d: %w", chNum, err)
	}
	if err := os.WriteFile(metaPath, data, 0644); err != nil {
		return fmt.Errorf("write meta %s: %w", metaPath, err)
	}

	return nil
}

// WriteChapterProvenanceSummary writes a single aggregated provenance.json
// in the parent of chaptersDir, summarizing all chapter metadata files.
// If individual meta.json files are present, they are merged into one summary.
// This is a lightweight aggregation — it does not duplicate the full meta.
func WriteChapterProvenanceSummary(chaptersDir string, taskID string, llmBackend string) {
	summary := map[string]interface{}{
		"task_id":     taskID,
		"llm_backend": llmBackend,
		"written_at":  time.Now().UTC().Format(time.RFC3339),
		"chapters":    []map[string]interface{}{},
	}

	// Scan for existing meta.json files
	entries, err := os.ReadDir(chaptersDir)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() || len(e.Name()) < 12 {
				continue
			}
			if len(e.Name()) < 10 || e.Name()[len(e.Name())-10:] != ".meta.json" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(chaptersDir, e.Name()))
			if err != nil {
				continue
			}
			var meta ChapterMeta
			if err := json.Unmarshal(data, &meta); err != nil {
				continue
			}
			summary["chapters"] = append(summary["chapters"].([]map[string]interface{}), map[string]interface{}{
				"chapter":        meta.Chapter,
				"title":          meta.Title,
				"source":         meta.Source,
				"bytes":          len(fmt.Sprintf("%v", meta)),
				"revision_round": meta.RevisionRound,
			})
		}
	}

	outPath := filepath.Join(filepath.Dir(chaptersDir), "provenance.json")
	data, _ := json.MarshalIndent(summary, "", "  ")
	_ = os.WriteFile(outPath, data, 0644)
}
