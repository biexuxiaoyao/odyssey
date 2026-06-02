package noveldomain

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
