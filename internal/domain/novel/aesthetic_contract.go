package noveldomain

// TextIntentContract defines the generic contract for intent-condition review.
// It declares what a text intends to achieve, what quality conditions must hold,
// and how repairs should (and should not) be performed.
type TextIntentContract struct {
	ID               string                 `json:"id"`
	Domain           string                 `json:"domain"`
	Intent           []string               `json:"intent"`
	ReaderContract   []string               `json:"reader_contract"`
	QualityConditions []TextIntentCondition `json:"quality_conditions"`
	FailureModes     []string               `json:"failure_modes"`
	PreferredRepairs []string               `json:"preferred_repairs"`
	ForbiddenRepairs []string               `json:"forbidden_repairs"`
	DomainProfile    NovelDomainProfile     `json:"domain_profile,omitempty"`
}

// TextIntentCondition declares a single quality condition with its expected progression.
type TextIntentCondition struct {
	ID          string `json:"id"`
	Description string `json:"description"`
}

// NovelDomainProfile holds novel-specific aesthetic configuration read from the contract.
type NovelDomainProfile struct {
	Motifs         []MotifProfile `json:"motifs"`
	AestheticObjects []AestheticObjectDef `json:"aesthetic_objects"`
	SilenceRules   []string       `json:"silence_rules"`
}

// MotifProfile defines an expected motif progression through the narrative.
type MotifProfile struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	ExpectedProgression []string `json:"expected_progression"`
}

// AestheticObjectDef defines an aesthetic object and its expected lifecycle stages.
type AestheticObjectDef struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	FirstApp         string   `json:"first_app,omitempty"`
	ExpectedLifecycle []string `json:"expected_lifecycle"`
}

// NovelAestheticContract is the novel-domain alias for TextIntentContract.
type NovelAestheticContract = TextIntentContract

// DefaultNovelContract returns the default contract for 病怏怏的中药味.
func DefaultNovelContract() *TextIntentContract {
	return &TextIntentContract{
		ID:     "bing-yang-yang-de-zhong-yao-wei",
		Domain: "novel",
		Intent: []string{
			"制造迟到认知、旧物回声、克制 BE 余味",
		},
		ReaderContract: []string{
			"读者相信他们真的相爱过",
			"读者相信他们没有能力抵达圆满",
		},
		QualityConditions: []TextIntentCondition{
			{
				ID:          "medicine_smell_as_fate",
				Description: "中药味从气味变成命运机制",
			},
		},
		FailureModes: []string{
			"为虐而虐",
			"解释过度",
			"沉默无内因",
		},
		PreferredRepairs: []string{
			"补动作证据",
			"加物件回声",
			"保留误读",
		},
		ForbiddenRepairs: []string{
			"直接表白",
			"提前解释",
			"强行外部事故",
		},
		DomainProfile: NovelDomainProfile{
			Motifs: []MotifProfile{
				{
					ID:   "medicine_smell",
					Name: "中药味",
					ExpectedProgression: []string{
						"atmosphere",
						"body_fact",
						"relationship_mechanism",
						"memory_trigger",
						"fate_symbol",
					},
				},
			},
			AestheticObjects: []AestheticObjectDef{
				{
					ID:       "thermos",
					FirstApp: "ch01",
					Name: "保温杯",
					ExpectedLifecycle: []string{
						"life_object",
						"relationship_object",
						"echo_object",
					},
				},
				{
					ID:       "letter_prescription",
						FirstApp: "ch06",
					Name: "信与药方",
					ExpectedLifecycle: []string{
						"life_object",
						"misread_object",
						"delayed_testimony",
					},
				},
			},
			SilenceRules: []string{
				"补动作证据，不补解释",
				"保留误读，不提前解开",
				"刻意留白默认进入 slow lane",
			},
		},
	}
}
