package scheduler

import "time"

type Lease struct {
	TaskID      string
	LeaseToken  string
	WorkerID    string
	AcquiredAt  time.Time
	HeartbeatAt time.Time
	ExpiresAt   time.Time
}

func NewLease(taskID string, leaseToken string, workerID string, now time.Time, ttl time.Duration) Lease {
	return Lease{
		TaskID:      taskID,
		LeaseToken:  leaseToken,
		WorkerID:    workerID,
		AcquiredAt:  now,
		HeartbeatAt: now,
		ExpiresAt:   now.Add(ttl),
	}
}

func (l Lease) IsExpired(now time.Time) bool {
	return !l.ExpiresAt.After(now)
}

func (l Lease) Renew(now time.Time, ttl time.Duration) Lease {
	l.HeartbeatAt = now
	l.ExpiresAt = now.Add(ttl)
	return l
}
