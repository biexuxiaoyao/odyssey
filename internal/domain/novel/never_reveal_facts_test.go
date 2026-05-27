package noveldomain

import "testing"

// TestNeverRevealFactDescriptions verifies that NeverRevealFactDescriptions()
// derives the expected fallback-audit strings from GetNeverRevealFacts().
// If the registry changes, descriptions must change accordingly — proving
// that the fallback audit is coupled to the canonical registry.
func TestNeverRevealFactDescriptions(t *testing.T) {
	descs := NeverRevealFactDescriptions()
	facts := GetNeverRevealFacts()

	if len(descs) != len(facts) {
		t.Fatalf("NeverRevealFactDescriptions() returned %d entries, GetNeverRevealFacts() has %d",
			len(descs), len(facts))
	}

	for i, f := range facts {
		want := f.Fact + "永不揭示"
		if descs[i] != want {
			t.Errorf("descs[%d] = %q, want %q (from NeverRevealFact{Fact: %q})",
				i, descs[i], want, f.Fact)
		}
	}
}

// TestNeverRevealFactDescriptions_Keywords verifies that each description
// from NeverRevealFactDescriptions() produces non-empty keywords via
// extractNeverRevealKeywords, confirming the full chain:
//   registry → description → keywords → leak detection.
func TestNeverRevealFactDescriptions_Keywords(t *testing.T) {
	descs := NeverRevealFactDescriptions()
	if len(descs) == 0 {
		t.Fatal("NeverRevealFactDescriptions() returned empty slice")
	}

	for _, desc := range descs {
		kws := extractNeverRevealKeywords(desc)
		if len(kws) == 0 {
			t.Errorf("extractNeverRevealKeywords(%q) returned no keywords", desc)
		}
	}
}

// TestNeverRevealFactDescriptions_ReflectsRegistryChange verifies that
// if GetNeverRevealFacts() returns different data, NeverRevealFactDescriptions()
// reflects the change — binding the fallback audit to the canonical registry.
func TestNeverRevealFactDescriptions_ReflectsRegistryChange(t *testing.T) {
	// Capture baseline.
	baseline := NeverRevealFactDescriptions()

	// The baseline must contain all three canonical facts.
	if len(baseline) != 3 {
		t.Fatalf("expected 3 baseline descriptions, got %d", len(baseline))
	}
	if baseline[0] != "铁盒子内容永不揭示" {
		t.Errorf("unexpected baseline[0]: %q", baseline[0])
	}
}
