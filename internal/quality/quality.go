package quality

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ValidationSeverity represents the severity level of a validation result.
type ValidationSeverity int

const (
	SeverityInfo     ValidationSeverity = iota // Info: informational, does not affect gate result
	SeverityWarn                               // Warn: warning, may affect gate result based on thresholds
	SeverityError                              // Error: error, typically causes gate failure
	SeverityCritical                           // Critical: critical failure, always causes gate failure unless explicitly allowed
	SeverityBlocker                            // Blocker: highest severity; blocks the pipeline unconditionally
)

const (
	Info     = SeverityInfo
	Warn     = SeverityWarn
	Error    = SeverityError
	Critical = SeverityCritical
	Blocker  = SeverityBlocker
)

func (s ValidationSeverity) String() string {
	switch s {
	case SeverityInfo:
		return "Info"
	case SeverityWarn:
		return "Warn"
	case SeverityError:
		return "Error"
	case SeverityCritical:
		return "Critical"
	case SeverityBlocker:
		return "Blocker"
	default:
		return "Unknown"
	}
}

// ExecutionMode defines how validators within a gate are executed.
type ExecutionMode int

const (
	ExecutionSequential ExecutionMode = iota // Sequential: validators run one after another
	ExecutionParallel                        // Parallel: validators run concurrently
)

const (
	Sequential = ExecutionSequential
	Parallel   = ExecutionParallel
)

func (m ExecutionMode) String() string {
	switch m {
	case ExecutionSequential:
		return "Sequential"
	case ExecutionParallel:
		return "Parallel"
	default:
		return "Unknown"
	}
}

// FailureActionType defines the action to take when a validation failure occurs.
type FailureActionType int

const (
	ActionRetry        FailureActionType = iota // Retry: retry the validation
	ActionDegrade                               // Degrade: degrade to a fallback state
	ActionHalt                                  // Halt: stop execution immediately
	ActionManualReview                          // ManualReview: flag for manual review
)

const (
	Retry        = ActionRetry
	Degrade      = ActionDegrade
	Halt         = ActionHalt
	ManualReview = ActionManualReview
)

func (a FailureActionType) String() string {
	switch a {
	case ActionRetry:
		return "Retry"
	case ActionDegrade:
		return "Degrade"
	case ActionHalt:
		return "Halt"
	case ActionManualReview:
		return "ManualReview"
	default:
		return "Unknown"
	}
}

// ValidationInput is the input provided to a validator.
type ValidationInput struct {
	TaskID           string
	State            string
	KnowledgeVersion string
	Context          map[string]interface{}
	Payload          []byte
}

// ValidationOutput is the result produced by a validator.
type ValidationOutput struct {
	Passed   bool
	Score    float64 // 0-100
	Weight   float64 // weight of this validator in weighted scoring
	Message  string
	Details  map[string]interface{}
	Severity ValidationSeverity
}

// Validator is the plugin interface that quality validators must implement.
type Validator interface {
	// Name returns the unique name of this validator.
	Name() string
	// Validate performs validation on the given input and returns the result.
	Validate(ctx context.Context, input ValidationInput) (ValidationOutput, error)
}

// GateThresholds defines the threshold criteria for a quality gate.
type GateThresholds struct {
	Name                   string
	Validators             []string
	ExecutionMode          ExecutionMode
	Thresholds             interface{}
	MinScore               float64 // minimum weighted total score (0-100)
	MinPassRate            float64 // minimum pass rate (0-1)
	CriticalFailureAllowed bool    // whether Critical severity failures are allowed
}

// FailureAction defines an action to take when a validation failure of a
// specific severity level is encountered.
type FailureAction struct {
	OnSeverity ValidationSeverity
	Action     FailureActionType
	MaxRetries int
	RetryDelay time.Duration
	DegradeTo  string // target state for degradation
	Message    string
}

// QualityGate defines a named quality gate with its configuration.
type QualityGate struct {
	Name           string
	Description    string
	Validators     []string // names of validators to execute
	ExecutionMode  ExecutionMode
	Thresholds     GateThresholds
	FailureActions []FailureAction
	Timeout        time.Duration
}

// ValidatorResult holds the result of a single validator execution.
type ValidatorResult struct {
	ValidatorName string
	Passed        bool
	Score         float64
	Weight        float64
	Message       string
	Severity      ValidationSeverity
	Duration      time.Duration
	Error         error
}

// GateResult holds the aggregated result of a quality gate evaluation.
type GateResult struct {
	GateName         string
	Passed           bool
	WeightedScore    float64
	PassRate         float64
	ValidatorResults []ValidatorResult
	FailureAction    *FailureAction // triggered failure action, if any
	Duration         time.Duration
	Error            error
}

type HistoryEntry struct {
	ID               string
	GateName         string
	TaskID           string
	State            string
	Passed           bool
	WeightedScore    float64
	PassRate         float64
	ValidatorResults []ValidatorResult
	FailureAction    *FailureAction
	Duration         time.Duration
	EvaluatedAt      time.Time
}

type HistoryStore interface {
	Record(ctx context.Context, entry HistoryEntry) error
	QueryByTask(ctx context.Context, taskID string, limit int) ([]HistoryEntry, error)
	QueryByGate(ctx context.Context, gateName string, limit int) ([]HistoryEntry, error)
	QueryByTimeRange(ctx context.Context, start, end time.Time, limit int) ([]HistoryEntry, error)
}

type MemoryHistoryStore struct {
	mu      sync.RWMutex
	entries []HistoryEntry
}

func NewMemoryHistoryStore() *MemoryHistoryStore {
	return &MemoryHistoryStore{
		entries: make([]HistoryEntry, 0),
	}
}

func (s *MemoryHistoryStore) Record(_ context.Context, entry HistoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, entry)
	return nil
}

func (s *MemoryHistoryStore) QueryByTask(_ context.Context, taskID string, limit int) ([]HistoryEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []HistoryEntry
	for i := len(s.entries) - 1; i >= 0 && len(result) < limit; i-- {
		if s.entries[i].TaskID == taskID {
			result = append(result, s.entries[i])
		}
	}
	return result, nil
}

func (s *MemoryHistoryStore) QueryByGate(_ context.Context, gateName string, limit int) ([]HistoryEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []HistoryEntry
	for i := len(s.entries) - 1; i >= 0 && len(result) < limit; i-- {
		if s.entries[i].GateName == gateName {
			result = append(result, s.entries[i])
		}
	}
	return result, nil
}

func (s *MemoryHistoryStore) QueryByTimeRange(_ context.Context, start, end time.Time, limit int) ([]HistoryEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []HistoryEntry
	for i := len(s.entries) - 1; i >= 0 && len(result) < limit; i-- {
		if !s.entries[i].EvaluatedAt.Before(start) && !s.entries[i].EvaluatedAt.After(end) {
			result = append(result, s.entries[i])
		}
	}
	return result, nil
}

// QualityRuntime defines the interface for the quality gate runtime.
type QualityRuntime interface {
	// RegisterValidator registers a validator plugin.
	RegisterValidator(v Validator) error
	// RegisterGate registers a quality gate configuration.
	RegisterGate(gate interface{}) error
	// EvaluateGate evaluates a named quality gate against the given input.
	EvaluateGate(ctx context.Context, gateName string, input ValidationInput) (GateResult, error)
	// ListGates returns all registered quality gates.
	ListGates() []QualityGate
	// ListValidators returns the names of all registered validators.
	ListValidators() []string
}

// MemoryQualityRuntime is an in-memory implementation of QualityRuntime.
type MemoryQualityRuntime struct {
	mu         sync.RWMutex
	validators map[string]Validator
	gates      map[string]QualityGate
	history    HistoryStore
}

// NewMemoryQualityRuntime creates a new MemoryQualityRuntime with default
// predefined gates registered.
func NewMemoryQualityRuntime() *MemoryQualityRuntime {
	r := &MemoryQualityRuntime{
		validators: make(map[string]Validator),
		gates:      make(map[string]QualityGate),
		history:    NewMemoryHistoryStore(),
	}
	r.registerPredefinedGates()
	return r
}

func (r *MemoryQualityRuntime) SetHistoryStore(store HistoryStore) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.history = store
}

func (r *MemoryQualityRuntime) GetHistoryStore() HistoryStore {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.history
}

// registerPredefinedGates registers the default quality gates.
func (r *MemoryQualityRuntime) registerPredefinedGates() {
	r.gates["pre_transition"] = QualityGate{
		Name:          "pre_transition",
		Description:   "Pre-transition quality check",
		Validators:    []string{},
		ExecutionMode: ExecutionSequential,
		Thresholds: GateThresholds{
			MinScore:               60,
			MinPassRate:            0.8,
			CriticalFailureAllowed: false,
		},
		Timeout: 30 * time.Second,
	}

	r.gates["post_transition"] = QualityGate{
		Name:          "post_transition",
		Description:   "Post-transition quality validation",
		Validators:    []string{},
		ExecutionMode: ExecutionParallel,
		Thresholds: GateThresholds{
			MinScore:               70,
			MinPassRate:            0.9,
			CriticalFailureAllowed: false,
		},
		FailureActions: []FailureAction{
			{OnSeverity: SeverityError, Action: ActionRetry, MaxRetries: 2, RetryDelay: 5 * time.Second},
			{OnSeverity: SeverityCritical, Action: ActionHalt},
			{OnSeverity: SeverityWarn, Action: ActionManualReview},
		},
		Timeout: 30 * time.Second,
	}

	r.gates["checkpoint_validation"] = QualityGate{
		Name:          "checkpoint_validation",
		Description:   "Checkpoint quality validation",
		Validators:    []string{},
		ExecutionMode: ExecutionSequential,
		Thresholds: GateThresholds{
			MinScore:               80,
			MinPassRate:            1.0,
			CriticalFailureAllowed: false,
		},
		Timeout: 30 * time.Second,
	}
}

// RegisterValidator registers a validator plugin by its name.
func (r *MemoryQualityRuntime) RegisterValidator(v Validator) error {
	if v == nil {
		return fmt.Errorf("validator must not be nil")
	}
	name := v.Name()
	if name == "" {
		return fmt.Errorf("validator name must not be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.validators[name]; exists {
		return fmt.Errorf("validator %q is already registered", name)
	}
	r.validators[name] = v
	return nil
}

// RegisterGate registers a quality gate configuration.
func (r *MemoryQualityRuntime) RegisterGate(value interface{}) error {
	gate, err := normalizeGate(value)
	if err != nil {
		return err
	}
	if gate.Name == "" {
		return fmt.Errorf("gate name must not be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.gates[gate.Name]; exists {
		return fmt.Errorf("gate %q is already registered", gate.Name)
	}
	r.gates[gate.Name] = gate
	return nil
}

func (r *MemoryQualityRuntime) UpsertGate(gate QualityGate) error {
	if gate.Name == "" {
		return fmt.Errorf("gate name must not be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gates[gate.Name] = gate
	return nil
}

func (r *MemoryQualityRuntime) GetGate(name string) (QualityGate, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	gate, ok := r.gates[name]
	return gate, ok
}

func normalizeGate(value interface{}) (QualityGate, error) {
	switch gate := value.(type) {
	case QualityGate:
		return gate, nil
	case GateThresholds:
		normalized := QualityGate{
			Name:          gate.Name,
			Validators:    append([]string(nil), gate.Validators...),
			ExecutionMode: gate.ExecutionMode,
			Thresholds: GateThresholds{
				MinScore:               gate.MinScore,
				MinPassRate:            gate.MinPassRate,
				CriticalFailureAllowed: gate.CriticalFailureAllowed,
			},
		}
		if nested, ok := gate.Thresholds.(GateThresholds); ok {
			normalized.Thresholds.MinScore = nested.MinScore
			normalized.Thresholds.MinPassRate = nested.MinPassRate
			normalized.Thresholds.CriticalFailureAllowed = nested.CriticalFailureAllowed
		}
		return normalized, nil
	default:
		return QualityGate{}, fmt.Errorf("unsupported quality gate type %T", value)
	}
}

// EvaluateGate evaluates a named quality gate against the given input.
func (r *MemoryQualityRuntime) EvaluateGate(ctx context.Context, gateName string, input ValidationInput) (GateResult, error) {
	r.mu.RLock()
	gate, ok := r.gates[gateName]
	if !ok {
		r.mu.RUnlock()
		return GateResult{}, fmt.Errorf("gate %q is not registered", gateName)
	}

	// Resolve validators for this gate.
	validators := make([]Validator, 0, len(gate.Validators))
	missing := make([]ValidatorResult, 0)
	for _, name := range gate.Validators {
		v, ok := r.validators[name]
		if !ok {
			missing = append(missing, ValidatorResult{
				ValidatorName: name,
				Passed:        false,
				Severity:      SeverityError,
				Error:         fmt.Errorf("validator %q is not registered", name),
			})
			continue
		}
		validators = append(validators, v)
	}
	r.mu.RUnlock()

	// Apply gate-level timeout.
	if gate.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, gate.Timeout)
		defer cancel()
	}

	start := time.Now()
	results := append(missing, r.executeValidators(ctx, gate.ExecutionMode, validators, input)...)
	duration := time.Since(start)

	gateResult := r.aggregateResults(gate, results, duration)

	r.mu.RLock()
	hist := r.history
	r.mu.RUnlock()
	if hist != nil {
		hist.Record(ctx, HistoryEntry{
			ID:               fmt.Sprintf("%s-%d", gateName, time.Now().UnixNano()),
			GateName:         gateName,
			TaskID:           input.TaskID,
			State:            input.State,
			Passed:           gateResult.Passed,
			WeightedScore:    gateResult.WeightedScore,
			PassRate:         gateResult.PassRate,
			ValidatorResults: gateResult.ValidatorResults,
			FailureAction:    gateResult.FailureAction,
			Duration:         gateResult.Duration,
			EvaluatedAt:      time.Now(),
		})
	}

	return gateResult, nil
}

// executeValidators runs the validators in the specified execution mode.
func (r *MemoryQualityRuntime) executeValidators(ctx context.Context, mode ExecutionMode, validators []Validator, input ValidationInput) []ValidatorResult {
	switch mode {
	case ExecutionParallel:
		return r.executeParallel(ctx, validators, input)
	default:
		return r.executeSequential(ctx, validators, input)
	}
}

// executeSequential runs validators one by one.
func (r *MemoryQualityRuntime) executeSequential(ctx context.Context, validators []Validator, input ValidationInput) []ValidatorResult {
	results := make([]ValidatorResult, 0, len(validators))
	for _, v := range validators {
		if ctx.Err() != nil {
			results = append(results, ValidatorResult{
				ValidatorName: v.Name(),
				Error:         ctx.Err(),
			})
			continue
		}
		result := r.runValidator(ctx, v, input)
		results = append(results, result)
	}
	return results
}

// executeParallel runs validators concurrently.
func (r *MemoryQualityRuntime) executeParallel(ctx context.Context, validators []Validator, input ValidationInput) []ValidatorResult {
	results := make([]ValidatorResult, len(validators))
	var wg sync.WaitGroup

	for i, v := range validators {
		i, v := i, v
		wg.Add(1)
		go func() {
			defer wg.Done()
			result := r.runValidator(ctx, v, input)
			results[i] = result
		}()
	}
	wg.Wait()
	return results
}

// runValidator executes a single validator and captures timing.
func (r *MemoryQualityRuntime) runValidator(ctx context.Context, v Validator, input ValidationInput) ValidatorResult {
	start := time.Now()
	output, err := v.Validate(ctx, input)
	duration := time.Since(start)

	if err != nil {
		return ValidatorResult{
			ValidatorName: v.Name(),
			Passed:        false,
			Severity:      SeverityError,
			Duration:      duration,
			Error:         err,
		}
	}

	return ValidatorResult{
		ValidatorName: v.Name(),
		Passed:        output.Passed,
		Score:         output.Score,
		Weight:        output.Weight,
		Message:       output.Message,
		Severity:      output.Severity,
		Duration:      duration,
	}
}

// aggregateResults computes the weighted score, pass rate, and determines
// whether the gate passed based on thresholds.
func (r *MemoryQualityRuntime) aggregateResults(gate QualityGate, results []ValidatorResult, duration time.Duration) GateResult {
	if len(results) == 0 {
		return GateResult{
			GateName:         gate.Name,
			Passed:           true,
			WeightedScore:    100,
			PassRate:         1,
			ValidatorResults: results,
			Duration:         duration,
		}
	}

	weightedScore := computeWeightedScore(results)
	passRate := computePassRate(results)

	// Check for critical failures.
	hasCriticalFailure := false
	for _, result := range results {
		if !result.Passed && result.Severity == SeverityCritical {
			hasCriticalFailure = true
			break
		}
	}

	// Determine if the gate passed.
	passed := weightedScore >= gate.Thresholds.MinScore &&
		passRate >= gate.Thresholds.MinPassRate

	if !gate.Thresholds.CriticalFailureAllowed && hasCriticalFailure {
		passed = false
	}
	for _, result := range results {
		if result.Error != nil {
			passed = false
			break
		}
	}

	// Find the highest severity among failures for failure action matching.
	triggeredAction := r.matchFailureAction(gate.FailureActions, results)

	return GateResult{
		GateName:         gate.Name,
		Passed:           passed,
		WeightedScore:    weightedScore,
		PassRate:         passRate,
		ValidatorResults: results,
		FailureAction:    triggeredAction,
		Duration:         duration,
	}
}

// computeWeightedScore calculates the weighted average score:
// sum(score * weight) / sum(weight).
func computeWeightedScore(results []ValidatorResult) float64 {
	var totalWeightedScore float64
	var totalWeight float64
	for _, result := range results {
		if result.Error != nil {
			continue
		}
		totalWeightedScore += result.Score * result.Weight
		totalWeight += result.Weight
	}
	if totalWeight == 0 {
		return 0
	}
	return totalWeightedScore / totalWeight
}

// computePassRate calculates the ratio of passed validators to total validators.
func computePassRate(results []ValidatorResult) float64 {
	if len(results) == 0 {
		return 1.0
	}
	passed := 0
	for _, result := range results {
		if result.Passed {
			passed++
		}
	}
	return float64(passed) / float64(len(results))
}

// matchFailureAction finds the appropriate failure action based on the
// highest severity level among failed validators.
func (r *MemoryQualityRuntime) matchFailureAction(actions []FailureAction, results []ValidatorResult) *FailureAction {
	if len(actions) == 0 {
		return nil
	}

	// Find the highest severity among failures.
	highestSeverity := SeverityInfo
	for _, result := range results {
		if !result.Passed && result.Severity > highestSeverity {
			highestSeverity = result.Severity
		}
	}

	if highestSeverity == SeverityInfo {
		return nil
	}

	// Find the matching failure action for the highest severity.
	for i := range actions {
		if actions[i].OnSeverity == highestSeverity {
			return &actions[i]
		}
	}

	// Fall back to the action with the closest lower severity.
	for severity := highestSeverity - 1; severity >= SeverityInfo; severity-- {
		for i := range actions {
			if actions[i].OnSeverity == severity {
				return &actions[i]
			}
		}
	}

	return nil
}

// ListGates returns all registered quality gates.
func (r *MemoryQualityRuntime) ListGates() []QualityGate {
	r.mu.RLock()
	defer r.mu.RUnlock()
	gates := make([]QualityGate, 0, len(r.gates))
	for _, gate := range r.gates {
		gates = append(gates, gate)
	}
	return gates
}

// ListValidators returns the names of all registered validators.
func (r *MemoryQualityRuntime) ListValidators() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.validators))
	for name := range r.validators {
		names = append(names, name)
	}
	return names
}
