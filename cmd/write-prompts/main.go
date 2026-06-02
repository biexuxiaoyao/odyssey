package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/odyssey-ai/odyssey/examples/plugins/novel"
	noveldomain "github.com/odyssey-ai/odyssey/internal/domain/novel"
)

func main() {
	outputDir := flag.String("output-dir", ".odyssey-data/zhongyaowei/generated", "output directory for prompts")
	novelDataDir := flag.String("novel-data-dir", "", "directory containing chapters.json (v2 packs/novel or legacy flat); loads chapter definitions from JSON instead of hardcoded AllChapters")
	flag.Parse()

	// Load chapter definitions via the canonical helper.
	chapterDefs, sourceInfo := noveldomain.LoadChapterDefsFromDataDirOrFallback(*novelDataDir, noveldomain.AllChapters)
	fmt.Fprintf(os.Stderr, "  Chapter source:   %s\n", sourceInfo.String())

	dir := *outputDir
	os.MkdirAll(dir, 0755)

	for _, ch := range chapterDefs {
		prompt := novel.BuildChapterPrompt(ch)
		path := fmt.Sprintf("%s/prompt_ch%02d.txt", dir, ch.Number)
		if err := os.WriteFile(path, []byte(prompt), 0644); err != nil {
			fmt.Printf("FAIL: %s: %v\n", path, err)
			return
		}
		fmt.Printf("Wrote: %s (%d bytes)\n", path, len(prompt))
	}
}
