package noveldomain

import "sync"

// CrossChapterKeyDetailTracker tracks which KeyDetails appear in which chapters.
// Thread-safe (singleflight via mutex). Used by staleDetailValidator to detect
// details that haven't been referenced for too many consecutive chapters.
type CrossChapterKeyDetailTracker struct {
	mu      sync.Mutex
	records map[string]map[int]bool // detailKey -> set of chapter numbers
}

// NewCrossChapterKeyDetailTracker returns an initialized tracker.
func NewCrossChapterKeyDetailTracker() *CrossChapterKeyDetailTracker {
	return &CrossChapterKeyDetailTracker{
		records: make(map[string]map[int]bool),
	}
}

// Record marks that a KeyDetail text was covered in the given chapter.
func (t *CrossChapterKeyDetailTracker) Record(detail string, chapterNum int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.records[detail] == nil {
		t.records[detail] = make(map[int]bool)
	}
	t.records[detail][chapterNum] = true
}

// GetStale returns details whose last appearance was more than maxGap chapters
// before currentChapter. A detail never recorded is not considered stale.
func (t *CrossChapterKeyDetailTracker) GetStale(currentChapter, maxGap int) []string {
	t.mu.Lock()
	defer t.mu.Unlock()

	var stale []string
	for detail, chapters := range t.records {
		lastSeen := 0
		for ch := range chapters {
			if ch > lastSeen {
				lastSeen = ch
			}
		}
		if lastSeen > 0 && currentChapter-lastSeen > maxGap {
			stale = append(stale, detail)
		}
	}
	return stale
}
