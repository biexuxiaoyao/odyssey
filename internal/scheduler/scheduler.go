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
