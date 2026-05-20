package main

import (
	"fmt"
	"os"

	"github.com/odyssey-ai/odyssey/examples/plugins/novel"
)

func main() {
	dir := ".odyssey-data/zhongyaowei/generated"
	os.MkdirAll(dir, 0755)

	for _, ch := range novel.AllChapters {
		prompt := novel.BuildChapterPrompt(ch)
		path := fmt.Sprintf("%s/prompt_ch%02d.txt", dir, ch.Number)
		if err := os.WriteFile(path, []byte(prompt), 0644); err != nil {
			fmt.Printf("FAIL: %s: %v\n", path, err)
			return
		}
		fmt.Printf("Wrote: %s (%d bytes)\n", path, len(prompt))
	}
}
