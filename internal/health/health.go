package health

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// HealthStatus represents the health of a component.
type HealthStatus string

const (
	Healthy   HealthStatus = "healthy"
	Degraded  HealthStatus = "degraded"
	Unhealthy HealthStatus = "unhealthy"
)

// CheckResult holds the result of a single health check.
type CheckResult struct {
	Name      string
	Status    HealthStatus
	Message   string
	Duration  time.Duration
	Timestamp time.Time
}

// HealthReport aggregates all check results.
type HealthReport struct {
	Status    HealthStatus
	Checks    []CheckResult
	Timestamp time.Time
}

// Checker performs a health check.
type Checker interface {
	Check(ctx context.Context) CheckResult
}

// CheckerFunc is an adapter to allow the use of ordinary functions as Checker.
type CheckerFunc func(ctx context.Context) CheckResult

func (f CheckerFunc) Check(ctx context.Context) CheckResult {
	return f(ctx)
}

// HealthService manages health checkers and produces reports.
type HealthService interface {
	AddChecker(name string, checker Checker)
	Check(ctx ...context.Context) HealthReport
	CheckComponent(name string) (CheckResult, bool)
}

// --- MemoryHealthService ---

// MemoryHealthService is an in-memory implementation of HealthService.
type MemoryHealthService struct {
	mu       sync.RWMutex
	checkers map[string]Checker
}

// NewMemoryHealthService creates a new MemoryHealthService.
func NewMemoryHealthService() *MemoryHealthService {
	return &MemoryHealthService{
		checkers: make(map[string]Checker),
	}
}

func (s *MemoryHealthService) AddChecker(name string, checker Checker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checkers[name] = checker
}

func (s *MemoryHealthService) Check(ctxs ...context.Context) HealthReport {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx := context.Background()
	if len(ctxs) > 0 && ctxs[0] != nil {
		ctx = ctxs[0]
	}

	now := time.Now()
	results := make([]CheckResult, 0, len(s.checkers))
	for name, checker := range s.checkers {
		start := time.Now()
		result := checker.Check(ctx)
		result.Name = name
		result.Duration = time.Since(start)
		if result.Timestamp.IsZero() {
			result.Timestamp = now
		}
		results = append(results, result)
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Name < results[j].Name
	})

	report := HealthReport{
		Checks:    results,
		Timestamp: now,
		Status:    Healthy,
	}
	for _, r := range results {
		if r.Status == Unhealthy {
			report.Status = Unhealthy
			break
		}
		if r.Status == Degraded {
			report.Status = Degraded
		}
	}
	return report
}

func (s *MemoryHealthService) CheckComponent(name string) (CheckResult, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	checker, ok := s.checkers[name]
	if !ok {
		return CheckResult{}, false
	}
	start := time.Now()
	result := checker.Check(context.Background())
	result.Name = name
	result.Duration = time.Since(start)
	if result.Timestamp.IsZero() {
		result.Timestamp = time.Now()
	}
	return result, true
}

// --- Predefined checkers ---

// StoreChecker returns a Checker that verifies store connectivity.
func StoreChecker(pingFunc func(ctx context.Context) error) Checker {
	return CheckerFunc(func(ctx context.Context) CheckResult {
		start := time.Now()
		err := pingFunc(ctx)
		duration := time.Since(start)
		if err != nil {
			return CheckResult{
				Status:   Unhealthy,
				Message:  fmt.Sprintf("store ping failed: %v", err),
				Duration: duration,
			}
		}
		return CheckResult{
			Status:   Healthy,
			Message:  "store is reachable",
			Duration: duration,
		}
	})
}

// LeaseChecker returns a Checker that detects expired leases.
// It calls listFunc to retrieve all lease data and checks each against nowFunc.
func LeaseChecker(
	listFunc func(ctx context.Context) ([]struct {
		TaskID    string
		WorkerID  string
		ExpiresAt time.Time
	}, error),
	nowFunc func() time.Time,
) Checker {
	return CheckerFunc(func(ctx context.Context) CheckResult {
		start := time.Now()
		leases, err := listFunc(ctx)
		duration := time.Since(start)
		if err != nil {
			return CheckResult{
				Status:   Unhealthy,
				Message:  fmt.Sprintf("lease check failed: %v", err),
				Duration: duration,
			}
		}
		now := nowFunc()
		expired := 0
		for _, lease := range leases {
			if lease.ExpiresAt.Before(now) {
				expired++
			}
		}
		if expired > 0 {
			return CheckResult{
				Status:   Degraded,
				Message:  fmt.Sprintf("%d expired lease(s) detected", expired),
				Duration: duration,
			}
		}
		return CheckResult{
			Status:   Healthy,
			Message:  "no expired leases",
			Duration: duration,
		}
	})
}
