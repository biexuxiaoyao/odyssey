package noveldomain

import (
	"fmt"
	"os"
	"path/filepath"
)

// ═══════════════════════════════════════════════════════════════
// chapter_source.go — canonical chapter definition resolution
//
// Every production function that needs chapter definitions should
// route through these helpers rather than referencing AllChapters
// directly. The helpers prefer p.chaptersDef (loaded from JSON at
// startup) and fall back to AllChapters only when no override is set.
//
// This keeps the loaded chaptersDef as the primary data source and
// makes the hardcoded AllChapters a pure fallback.
// ═══════════════════════════════════════════════════════════════

// SourceInfo describes where chapter definitions were loaded from.
type SourceInfo struct {
	Source       string `json:"source"`        // "v2_packs_novel", "legacy_flat", "fallback_all_chapters"
	Path         string `json:"path"`          // file path loaded from (empty for fallback)
	ChapterCount int    `json:"chapter_count"` // number of chapters loaded
}

// Source returns a human-readable description for CLI logging.
func (s SourceInfo) String() string {
	switch s.Source {
	case "v2_packs_novel":
		return fmt.Sprintf("v2 packs/novel: %s (%d chapters)", s.Path, s.ChapterCount)
	case "legacy_flat":
		return fmt.Sprintf("legacy flat: %s (%d chapters)", s.Path, s.ChapterCount)
	case "fallback_all_chapters":
		return fmt.Sprintf("hardcoded AllChapters fallback (%d chapters)", s.ChapterCount)
	default:
		return fmt.Sprintf("%s (%d chapters)", s.Source, s.ChapterCount)
	}
}

// LoadChapterDefsFromDataDirOrFallback attempts to load chapter definitions
// from a data directory. When dataDir is empty or no chapters.json is found,
// it returns the fallback slice with SourceInfo indicating fallback was used.
//
// Resolution order:
//  1. <dataDir>/packs/novel/chapters.json (v2 packs layout)
//  2. <dataDir>/chapters.json (legacy flat layout)
//  3. fallback AllChapters (when neither exists or dataDir is empty)
//
// Use this in CLI commands to consolidate chapter definition loading and
// eliminate direct AllChapters references from production code.
func LoadChapterDefsFromDataDirOrFallback(dataDir string, fallback []ChapterDef) ([]ChapterDef, SourceInfo) {
	if dataDir == "" {
		return fallback, SourceInfo{
			Source:       "fallback_all_chapters",
			Path:         "",
			ChapterCount: len(fallback),
		}
	}

	// Try v2 packs/novel first
	v2Path := filepath.Join(dataDir, "packs", "novel", "chapters.json")
	if chapters, err := loadChaptersJSON(v2Path); err == nil {
		return chapters, SourceInfo{
			Source:       "v2_packs_novel",
			Path:         v2Path,
			ChapterCount: len(chapters),
		}
	}

	// Fall back to legacy flat layout
	legacyPath := filepath.Join(dataDir, "chapters.json")
	if chapters, err := loadChaptersJSON(legacyPath); err == nil {
		return chapters, SourceInfo{
			Source:       "legacy_flat",
			Path:         legacyPath,
			ChapterCount: len(chapters),
		}
	}

	// No chapters.json found — use fallback with a warning
	fmt.Fprintf(os.Stderr, "⚠ no chapters.json found at %s — falling back to hardcoded AllChapters\n", dataDir)
	return fallback, SourceInfo{
		Source:       "fallback_all_chapters",
		Path:         "",
		ChapterCount: len(fallback),
	}
}

// chapterDefsOrFallback returns the chapter definition slice to use.
// Prefers p.chaptersDef when set; falls back to AllChapters.
func (p *Plugin) chapterDefsOrFallback() []ChapterDef {
	if len(p.chaptersDef) > 0 {
		return p.chaptersDef
	}
	return AllChapters
}

// chapterDef returns the ChapterDef for a 1-indexed chapter number.
// Prefers p.chaptersDef when set; falls back to AllChapters.
// Returns (ChapterDef, false) when chapterNum is out of bounds.
func (p *Plugin) chapterDef(chapterNum int) (ChapterDef, bool) {
	defs := p.chapterDefsOrFallback()
	if chapterNum < 1 || chapterNum > len(defs) {
		return ChapterDef{}, false
	}
	return defs[chapterNum-1], true
}

// chapterDefsOrAllChapters is the standalone (non-method) variant for
// functions that don't have access to a *Plugin receiver.
// Prefers defs when non-empty; falls back to AllChapters.
func chapterDefsOrAllChapters(defs []ChapterDef) []ChapterDef {
	if len(defs) > 0 {
		return defs
	}
	return AllChapters
}

// chapterDefOrAllChapters returns the ChapterDef for a 1-indexed
// chapter number from a provided slice. Falls back to AllChapters
// when the slice is empty. Returns (ChapterDef, false) when
// chapterNum is out of bounds.
func chapterDefOrAllChapters(defs []ChapterDef, chapterNum int) (ChapterDef, bool) {
	defs = chapterDefsOrAllChapters(defs)
	if chapterNum < 1 || chapterNum > len(defs) {
		return ChapterDef{}, false
	}
	return defs[chapterNum-1], true
}
