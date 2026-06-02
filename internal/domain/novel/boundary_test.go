package noveldomain

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ── Boundary tests ─────────────────────────────────────────────
//
// These tests verify that Odyssey core packages do not directly
// import domain/novel, and that AllChapters in CLI commands is
// only used through the canonical LoadChapterDefsFromDataDirOrFallback
// helper.
//
// They are intentionally not brittle: test files (*_test.go) are
// excluded from the checks so test code can reference AllChapters
// freely.

// forEachGoFile walks all .go files under root (excluding vendor and test files)
// and calls fn for each.
func forEachGoFile(root string, fn func(path string) error) error {
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.Contains(path, "/vendor/") || strings.Contains(path, "\\vendor\\") {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		return fn(path)
	})
}

// parseImports returns the set of import paths found in the Go file at path.
func parseImports(path string) (map[string]bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	imports := make(map[string]bool)
	for _, spec := range f.Imports {
		if spec.Path != nil {
			imports[spec.Path.Value] = true
		}
	}
	return imports, nil
}

// TestBoundary_CorePackagesDoNotImportNovelDomain verifies that core
// Odyssey packages (runtime, workflow, pack, mediapack) do not import
// domain/novel.
func TestBoundary_CorePackagesDoNotImportNovelDomain(t *testing.T) {
	projectRoot := findProjectRoot(t)
	corePkgs := []string{
		filepath.Join(projectRoot, "internal", "runtime"),
		filepath.Join(projectRoot, "internal", "workflow"),
		filepath.Join(projectRoot, "internal", "pack"),
		filepath.Join(projectRoot, "internal", "mediapack"),
	}

	forbiddenImport := `"github.com/odyssey-ai/odyssey/internal/domain/novel"`
	violations := make(map[string][]string)

	for _, pkgDir := range corePkgs {
		if _, err := os.Stat(pkgDir); os.IsNotExist(err) {
			t.Logf("⚠ skipping non-existent directory: %s", pkgDir)
			continue
		}
		err := forEachGoFile(pkgDir, func(path string) error {
			imports, err := parseImports(path)
			if err != nil {
				t.Logf("⚠ cannot parse %s: %v", path, err)
				return nil // tolerate parse errors
			}
			if imports[forbiddenImport] {
				rel, _ := filepath.Rel(projectRoot, path)
				violations[rel] = append(violations[rel], forbiddenImport)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", pkgDir, err)
		}
	}

	for path, imps := range violations {
		for _, imp := range imps {
			t.Errorf("forbidden import %s in %s", imp, path)
		}
	}
	if len(violations) > 0 {
		t.Errorf("%d file(s) import domain/novel from core packages", len(violations))
	} else {
		t.Logf("✅ all core packages clean: no domain/novel import")
	}
}

// TestBoundary_CLIAllChaptersOnlyThroughHelper verifies that CLI commands
// (cmd/odyssey-novel-*) only reference AllChapters as a fallback argument
// passed to LoadChapterDefsFromDataDirOrFallback (or similar helper).
//
// Allowed patterns:
//   - LoadChapterDefsFromDataDirOrFallback(..., domainnovel.AllChapters)
//   - LoadChapterDefsFromDataDirOrFallback(..., noveldomain.AllChapters)
//   - Comments mentioning AllChapters
//
// Disallowed: direct iteration over AllChapters, slices of AllChapters,
// indexing AllChapters, etc.
//
// Test files (*_test.go) are exempt.
func TestBoundary_CLIAllChaptersOnlyThroughHelper(t *testing.T) {
	projectRoot := findProjectRoot(t)
	cliDirs := []string{
		filepath.Join(projectRoot, "cmd", "odyssey-novel-generate"),
		filepath.Join(projectRoot, "cmd", "odyssey-novel-quality"),
		filepath.Join(projectRoot, "cmd", "odyssey-novel-sim"),
		filepath.Join(projectRoot, "cmd", "write-prompts"),
	}

	disallowedPatterns := []string{
		"novel.AllChapters",
		"noveldomain.AllChapters",
		"domainnovel.AllChapters",
	}

	violations := make(map[string][]string)

	for _, cliDir := range cliDirs {
		if _, err := os.Stat(cliDir); os.IsNotExist(err) {
			continue
		}
		err := forEachGoFile(cliDir, func(path string) error {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			content := string(data)
			for _, pat := range disallowedPatterns {
				// If the AllChapters reference is inside a function argument
				// to LoadChapterDefsFromDataDirOrFallback, it's allowed.
				// Otherwise flag it.
				idx := 0
				for {
					pos := strings.Index(content[idx:], pat)
					if pos < 0 {
						break
					}
					absPos := idx + pos

					// Check if this is a fallback argument to the canonical helper
					// Look backwards for "LoadChapterDefsFromDataDirOrFallback("
					start := absPos - 120
					if start < 0 {
						start = 0
					}
					context := content[start : absPos+len(pat)+20]
					if strings.Contains(context, "LoadChapterDefsFromDataDirOrFallback(") {
						// Allowed — it's used as fallback parameter
						idx = absPos + len(pat)
						continue
					}

					// Check if it's inside a comment
					lineStart := absPos
					for lineStart > 0 && content[lineStart-1] != '\n' {
						lineStart--
					}
					line := content[lineStart : absPos+len(pat)]
					if strings.Contains(line, "//") {
						// Allowed — it's in a comment
						idx = absPos + len(pat)
						continue
					}

					rel, _ := filepath.Rel(projectRoot, path)
					violations[rel] = append(violations[rel], pat)
					idx = absPos + len(pat)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", cliDir, err)
		}
	}

	for path, pats := range violations {
		for _, pat := range pats {
			t.Errorf("direct %s usage in %s (should go through LoadChapterDefsFromDataDirOrFallback)", pat, path)
		}
	}
	if len(violations) > 0 {
		t.Errorf("%d CLI file(s) use AllChapters directly", len(violations))
	} else {
		t.Logf("✅ all CLI files use AllChapters only through the canonical helper")
	}
}

// findProjectRoot walks up from the test to find the go.mod root.
func findProjectRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("cannot find project root (go.mod)")
		}
		dir = parent
	}
}
