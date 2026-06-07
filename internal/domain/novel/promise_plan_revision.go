package noveldomain

import "fmt"

// promiseID returns a safe identifier for a promise, falling back to
// the first 24 runes of the description when promise_id is empty.
func promiseID(p NovelPromise) string {
	if p.PromiseID != "" {
		return p.PromiseID
	}
	runes := []rune(p.Description)
	if len(runes) > 24 {
		return string(runes[:24])
	}
	if len(runes) > 0 {
		return p.Description
	}
	return "<unnamed_promise>"
}

// forceArcID returns a safe identifier for a force arc, falling back to
// name and then to a literal fallback when both force_id and name are empty.
func forceArcID(fa NovelForceArc) string {
	if fa.ForceID != "" {
		return fa.ForceID
	}
	if fa.Name != "" {
		return fa.Name
	}
	return "<unnamed_force_arc>"
}

// BuildChapterPromiseHints generates Chinese revision hints for a given chapter
// based on the NovelPromisePlan. It covers four rules:
//
//	a) Promise setups  (created_chapter == chapter)
//	b) Promise payoffs (expected_resolution == chapter)
//	c) Force arc behaviors with behavior.chapter == chapter
//	d) Force arc resolutions where resolution_chapter == chapter
//
// High-weight promises (weight >= 0.8) are annotated with "/high-weight".
// Returns nil when plan is nil or no hints match the chapter.
func BuildChapterPromiseHints(plan *NovelPromisePlan, chapter int) []string {
	if plan == nil {
		return nil
	}
	var hints []string

	// a) Promise setup: created_chapter == chapter — only protect establishment,
	//    do not write the resolution early.
	for _, p := range plan.Promises {
		if p.CreatedChapter != chapter {
			continue
		}
		weightTag := ""
		if p.Weight >= 0.8 {
			weightTag = "/high-weight"
		}
		hint := fmt.Sprintf("promise setup [%s%s]: %s；本章只保护建立，不提前兑现 ch%d",
			promiseID(p), weightTag, p.Description, p.ExpectedResolution)
		hints = append(hints, hint)
	}

	// b) Promise payoff: expected_resolution == chapter — check referents
	//    and emotional/plot fulfillment.
	for _, p := range plan.Promises {
		if p.ExpectedResolution != chapter {
			continue
		}
		weightTag := ""
		if p.Weight >= 0.8 {
			weightTag = "/high-weight"
		}
		hint := fmt.Sprintf("promise payoff [%s%s]: %s；需要检查 referents 与情感/情节兑现",
			promiseID(p), weightTag, p.Description)
		hints = append(hints, hint)
	}

	// c) Force arc behaviors where behavior.chapter == chapter — retain
	//    the behavior pressure in this chapter.
	for _, fa := range plan.ForceArcs {
		for _, b := range fa.Behaviors {
			if b.Chapter != chapter {
				continue
			}
			hint := fmt.Sprintf("force behavior [%s]: %s", forceArcID(fa), b.Description)
			hints = append(hints, hint)
		}
	}

	// d) Force arc resolution: resolution_chapter == chapter — this chapter
	//    is the resolution / turning point of the force arc.
	for _, fa := range plan.ForceArcs {
		if fa.ResolutionChapter != chapter {
			continue
		}
		hint := fmt.Sprintf("force resolution [%s]: %s；本章是力场弧的 resolution/转折点",
			forceArcID(fa), fa.Description)
		hints = append(hints, hint)
	}

	return hints
}
