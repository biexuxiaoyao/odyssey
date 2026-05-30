package scheduler

import (
	"testing"
	"time"
)

func TestLease_New(t *testing.T) {
	now := time.Now().UTC()
	l := NewLease("task-1", "tok-1", "worker-1", now, 30*time.Second)
	if l.TaskID != "task-1" {
		t.Fatalf("expected task-1, got %s", l.TaskID)
	}
	if l.LeaseToken != "tok-1" {
		t.Fatalf("expected tok-1, got %s", l.LeaseToken)
	}
	if l.WorkerID != "worker-1" {
		t.Fatalf("expected worker-1, got %s", l.WorkerID)
	}
	if !l.AcquiredAt.Equal(now) {
		t.Fatal("AcquiredAt should match now")
	}
	if !l.ExpiresAt.After(now) {
		t.Fatal("ExpiresAt should be after now")
	}
}

func TestLease_IsExpired(t *testing.T) {
	now := time.Now().UTC()
	l := NewLease("task-1", "tok-1", "worker-1", now, 30*time.Second)
	if l.IsExpired(now) {
		t.Fatal("lease should not be expired at acquisition time")
	}
	if !l.IsExpired(now.Add(31 * time.Second)) {
		t.Fatal("lease should be expired after TTL")
	}
}

func TestLease_Renew(t *testing.T) {
	now := time.Now().UTC()
	l := NewLease("task-1", "tok-1", "worker-1", now, 30*time.Second)

	// Simulate renewal after 15 seconds.
	later := now.Add(15 * time.Second)
	l = l.Renew(later, 30*time.Second)
	if !l.HeartbeatAt.Equal(later) {
		t.Fatal("HeartbeatAt should be updated to renewal time")
	}
	if !l.ExpiresAt.After(later.Add(25 * time.Second)) {
		t.Fatal("ExpiresAt should be extended after renewal")
	}
}

func TestLease_IsExpiredAfterRenewal(t *testing.T) {
	now := time.Now().UTC()
	l := NewLease("task-1", "tok-1", "worker-1", now, 1*time.Second)
	l = l.Renew(now.Add(1*time.Second), 30*time.Second)
	if l.IsExpired(now.Add(2 * time.Second)) {
		t.Fatal("lease should not expire immediately after renewal with new TTL")
	}
}
