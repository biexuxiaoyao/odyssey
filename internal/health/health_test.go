package health

import (
	"context"
	"testing"
)

func TestMemoryHealthService_CheckDefault(t *testing.T) {
	s := NewMemoryHealthService()
	report := s.Check(context.Background())
	if report.Status != Healthy {
		t.Fatalf("expected healthy, got %s", report.Status)
	}
}

func TestMemoryHealthService_WithChecker(t *testing.T) {
	s := NewMemoryHealthService()
	s.AddChecker("pass", CheckerFunc(func(ctx context.Context) CheckResult {
		return CheckResult{Name: "pass", Status: Healthy}
	}))
	report := s.Check(context.Background())
	if report.Status != Healthy {
		t.Fatalf("expected healthy, got %s", report.Status)
	}
	found := false
	for _, c := range report.Checks {
		if c.Name == "pass" && c.Status == Healthy {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected registered check to pass")
	}
}

func TestMemoryHealthService_FailureDegradesStatus(t *testing.T) {
	s := NewMemoryHealthService()
	s.AddChecker("fail", CheckerFunc(func(ctx context.Context) CheckResult {
		return CheckResult{Name: "fail", Status: Unhealthy}
	}))
	report := s.Check(context.Background())
	if report.Status != Unhealthy {
		t.Fatalf("expected unhealthy, got %s", report.Status)
	}
}

func TestMemoryHealthService_CheckComponent(t *testing.T) {
	s := NewMemoryHealthService()
	s.AddChecker("comp", CheckerFunc(func(ctx context.Context) CheckResult {
		return CheckResult{Name: "comp", Status: Degraded}
	}))
	result, ok := s.CheckComponent("comp")
	if !ok {
		t.Fatal("expected component to be found")
	}
	if result.Status != Degraded {
		t.Fatalf("expected degraded, got %s", result.Status)
	}
}

func TestStoreChecker(t *testing.T) {
	c := StoreChecker(func(ctx context.Context) error { return nil })
	result := c.Check(context.Background())
	if result.Status != Healthy {
		t.Fatalf("expected healthy, got %s", result.Status)
	}
}
