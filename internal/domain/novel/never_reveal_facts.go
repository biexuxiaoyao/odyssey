package noveldomain

// NeverRevealFact represents a fact the narrative deliberately never discloses.
type NeverRevealFact struct {
	ID     string `json:"id"`
	Fact   string `json:"fact"`
	Reason string `json:"reason"`
}

// GetNeverRevealFacts returns the list of facts the narrative deliberately
// never discloses. These are used by the final audit to detect leaks in
// generated chapter prose.
func GetNeverRevealFacts() []NeverRevealFact {
	return []NeverRevealFact{
		{ID: "nr_iron_box", Fact: "铁盒子内容", Reason: "narrative negative space — never reveal is the point"},
		{ID: "nr_diary_words", Fact: "日记第5章划掉的字", Reason: "reader must imagine what was erased"},
		{ID: "nr_milan_thermos", Fact: "米兰保温杯的主人", Reason: "emotional anchor without definitive closure"},
	}
}

// NeverRevealFactDescriptions returns the fallback-audit fact descriptions
// derived from GetNeverRevealFacts(). Each entry is Fact+"永不揭示" as
// expected by inlineWEFinalAudit().
func NeverRevealFactDescriptions() []string {
	facts := GetNeverRevealFacts()
	descs := make([]string, len(facts))
	for i, f := range facts {
		descs[i] = f.Fact + "永不揭示"
	}
	return descs
}
