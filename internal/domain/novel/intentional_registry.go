package noveldomain

// IntentionalRegistry holds all intentional design decisions that must
// not be "fixed" by quality pipelines.
//
// These maps mark plot threads / objects that are intentionally left
// open by design (e.g. ambient mood threads, deliberate ambiguity).
// Items listed here become `intentional_choice` residuals in the
// final audit — surfaced for visibility but NOT counted as failures.
//
// DO NOT add real unresolved bugs here (e.g. 米兰味道, 黑色歪骨伞,
// meta belief drift). Those must remain `prose_unresolved` until
// fixed in prose. Seed only items confirmed open-by-design in
// plot_threads.yaml or chapter notes.
//
// Each entry's value is a short reason string for documentation /
// report use.
//
// PlotThreads is empty by design: all 8 current plot threads
// (药味联结, 江辞的退缩, 宋晚的不追问, 苏念北的契约, 车站错过,
// 婚礼的雨, 药盒误信, 米兰味道) are genuinely resolved in the narrative
// arc. If a future thread is intentionally left unresolved (e.g. an
// ambient mood thread that never "closes"), add it here.
type IntentionalRegistry struct {
	Objects     map[string]string `json:"objects"`      // object key -> why intentionally ambiguous
	PlotThreads map[string]string `json:"plot_threads"` // thread name -> closure status reason
}

// GetIntentionalRegistry returns the current novel's intentional design
// decisions that must not be "fixed" by quality pipelines.
func GetIntentionalRegistry() *IntentionalRegistry {
	return &IntentionalRegistry{
		Objects: map[string]string{
			// 铁盒子 — trajectory "永不揭示", contents deliberately never
			// revealed and burned. Essential narrative negative space: the
			// reader is meant to wonder, not to know.
			"铁盒子": "contents deliberately never revealed — essential narrative negative space",

			// 照片（走廊背影） — trajectory "暗线", fate deliberately ambiguous
			// (possibly burned). Serves as emotional anchor for the unspoken
			// relationship; resolution would diminish its weight.
			"照片（走廊背影）": "fate deliberately ambiguous — emotional anchor without definitive closure",
		},
		PlotThreads: map[string]string{},
	}
}
