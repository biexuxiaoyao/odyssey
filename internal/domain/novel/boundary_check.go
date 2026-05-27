package noveldomain

import (
	"fmt"
	"sort"
	"strings"
)

// FormatBoundaryCheck produces a text summary of all zhongyaowei-specific
// assets currently wired into the system. It groups by asset category and
// concludes with an explicit "these are zhongyaowei-specific" statement.
//
// This is the output for -format boundary-check.
func FormatBoundaryCheck() string {
	var b strings.Builder

	// ── 1. Diagnostic constants ──
	params := GetDiagnosticConfig()
	zhongyaoweiCount := 0
	for _, p := range params {
		if p.Domain == "zhongyaowei-specific" {
			zhongyaoweiCount++
		}
	}
	fmt.Fprintf(&b, "=== Diagnostic Constants ===\n")
	fmt.Fprintf(&b, "  Total: %d parameters, %d zhongyaowei-specific\n", len(params), zhongyaoweiCount)
	for _, p := range params {
		fmt.Fprintf(&b, "  %-30s = %-12s [%s]\n", p.Name, p.Value, p.Domain)
	}

	// ── 2. Marker lists ──
	fmt.Fprintf(&b, "\n=== Marker Lists ===\n")
	fmt.Fprintf(&b, "  bodyPainMarkers:          %d markers (zhongyaowei-specific)\n", len(bodyPainMarkers))
	fmt.Fprintf(&b, "  abstractTragedyMarkers:   %d markers (zhongyaowei-specific)\n", len(abstractTragedyMarkers))
	fmt.Fprintf(&b, "  embodimentSensoryMarkers: %d markers (zhongyaowei-specific)\n", len(embodimentSensoryMarkers))

	// ── 3. Known irony chapters ──
	fmt.Fprintf(&b, "\n=== Known Irony Chapters ===\n")
	ironyNums := make([]int, 0, len(knownIronyChapters))
	for ch := range knownIronyChapters {
		ironyNums = append(ironyNums, ch)
	}
	sort.Ints(ironyNums)
	ironyLabels := make([]string, len(ironyNums))
	for i, n := range ironyNums {
		ironyLabels[i] = fmt.Sprintf("ch%02d", n)
	}
	fmt.Fprintf(&b, "  %d chapters: %s (zhongyaowei-specific)\n", len(ironyNums), strings.Join(ironyLabels, ", "))

	// ── 4. Beat type weights ──
	fmt.Fprintf(&b, "\n=== Beat Type Weights ===\n")
	beatNames := make([]string, 0, len(beatTypeWeight))
	for name := range beatTypeWeight {
		beatNames = append(beatNames, name)
	}
	sort.Strings(beatNames)
	for _, name := range beatNames {
		fmt.Fprintf(&b, "  %-20s = %.0f\n", name, beatTypeWeight[name])
	}
	fmt.Fprintf(&b, "  %d beat types (zhongyaowei-specific)\n", len(beatTypeWeight))

	// ── 5. Intentional registry ──
	fmt.Fprintf(&b, "\n=== Intentional Registry ===\n")
	ir := GetIntentionalRegistry()
	fmt.Fprintf(&b, "  Intentional objects: %d\n", len(ir.Objects))
	for name, reason := range ir.Objects {
		fmt.Fprintf(&b, "    - %s: %s\n", name, reason)
	}
	fmt.Fprintf(&b, "  Intentional plot threads: %d\n", len(ir.PlotThreads))
	for name, reason := range ir.PlotThreads {
		fmt.Fprintf(&b, "    - %s: %s\n", name, reason)
	}
	fmt.Fprintf(&b, "  (zhongyaowei-specific)\n")

	// ── 6. Never-reveal facts ──
	fmt.Fprintf(&b, "\n=== Never-Reveal Facts ===\n")
	nrf := GetNeverRevealFacts()
	fmt.Fprintf(&b, "  %d facts:\n", len(nrf))
	for _, f := range nrf {
		fmt.Fprintf(&b, "    - [%s] %s (%s)\n", f.ID, f.Fact, f.Reason)
	}
	fmt.Fprintf(&b, "  (zhongyaowei-specific)\n")

	// ── 7. Cognitive closure registry ──
	fmt.Fprintf(&b, "\n=== Cognitive Closure Registry ===\n")
	cc := GetCognitiveClosureExpectations()
	fmt.Fprintf(&b, "  %d expected closures:\n", len(cc))
	for _, gap := range cc {
		fmt.Fprintf(&b, "    - [%s] %s ↔ %s: %s (expected ch%02d)\n",
			gap.GapID, gap.CharacterA, gap.CharacterB, gap.Description, gap.ExpectedClosureChapter)
	}
	fmt.Fprintf(&b, "  (zhongyaowei-specific)\n")

	// ── 8. Known bugs registry ──
	fmt.Fprintf(&b, "\n=== Known Bugs Registry ===\n")
	kb := GetKnownBugs()
	fmt.Fprintf(&b, "  %d known bugs:\n", len(kb))
	for _, bug := range kb {
		fmt.Fprintf(&b, "    - [%s] %s: %s\n", bug.ID, bug.Label, bug.Description)
		fmt.Fprintf(&b, "      keywords: %s\n", strings.Join(bug.Keywords, ", "))
	}
	fmt.Fprintf(&b, "  (zhongyaowei-specific)\n")

	// ── Conclusion ──
	fmt.Fprintf(&b, "\n=== Boundary Summary ===\n")
	fmt.Fprintf(&b, "  ALL assets listed above are zhongyaowei-specific.\n")
	fmt.Fprintf(&b, "  Cross-work migration requires full replacement of:\n")
	fmt.Fprintf(&b, "    - %d diagnostic parameters\n", zhongyaoweiCount)
	fmt.Fprintf(&b, "    - 3 marker lists (%d total markers)\n", len(bodyPainMarkers)+len(abstractTragedyMarkers)+len(embodimentSensoryMarkers))
	fmt.Fprintf(&b, "    - %d irony chapters\n", len(ironyNums))
	fmt.Fprintf(&b, "    - %d beat type weights\n", len(beatTypeWeight))
	fmt.Fprintf(&b, "    - %d intentional objects + %d intentional plot threads\n", len(ir.Objects), len(ir.PlotThreads))
	fmt.Fprintf(&b, "    - %d never-reveal facts\n", len(nrf))
	fmt.Fprintf(&b, "    - %d cognitive closure expectations\n", len(cc))
	fmt.Fprintf(&b, "    - %d known bugs\n", len(kb))

	return b.String()
}
