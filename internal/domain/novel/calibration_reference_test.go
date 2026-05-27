package noveldomain

import (
	"testing"
)

func TestResolveReferenceProfile_DefaultZhongyaowei(t *testing.T) {
	lexicon, thresholds, err := ResolveReferenceProfile("zhongyaowei")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if lexicon == nil {
		t.Fatal("expected non-nil lexicon")
	}
	if thresholds == nil {
		t.Fatal("expected non-nil thresholds")
	}
	if len(lexicon.BodyPainMarkers) == 0 {
		t.Error("expected non-empty BodyPainMarkers")
	}
	if len(lexicon.AbstractTragedyMarkers) == 0 {
		t.Error("expected non-empty AbstractTragedyMarkers")
	}
	if len(lexicon.EmbodimentSensoryMarkers) == 0 {
		t.Error("expected non-empty EmbodimentSensoryMarkers")
	}
	if thresholds.GapThreshold == 0 {
		t.Error("expected non-zero GapThreshold")
	}
}

func TestResolveReferenceProfile_UnknownProfile(t *testing.T) {
	lexicon, thresholds, err := ResolveReferenceProfile("nonexistent")
	if err == nil {
		t.Fatal("expected error for unknown profile")
	}
	if lexicon != nil {
		t.Error("expected nil lexicon for unknown profile")
	}
	if thresholds != nil {
		t.Error("expected nil thresholds for unknown profile")
	}
}
