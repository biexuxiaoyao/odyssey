package noveldomain

import (
	"context"
	"fmt"
	"os"
	"sync"
)

// FileLLM reads pre-generated chapter text from disk.
// Chapter files are expected at dir/chXX.txt (e.g., dir/ch01.txt).
// This allows using real LLM-generated content produced externally (e.g., by Claude sub-agents).
type FileLLM struct {
	dir string
	mu  sync.RWMutex
}

func NewFileLLM(dir string) *FileLLM {
	return &FileLLM{dir: dir}
}

func (f *FileLLM) Generate(_ context.Context, prompt string) (string, error) {
	ch := parseChapterPrompt(prompt)
	if ch.num <= 0 {
		return "", fmt.Errorf("file_llm: could not parse chapter number from prompt")
	}

	f.mu.RLock()
	defer f.mu.RUnlock()

	path := fmt.Sprintf("%s/ch%02d.txt", f.dir, ch.num)
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("file_llm: read %s: %w", path, err)
	}
	return string(data), nil
}
