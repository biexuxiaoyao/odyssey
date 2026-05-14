package idempotency

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

type InvocationStatus string

const (
	InvocationStarted   InvocationStatus = "started"
	InvocationCompleted InvocationStatus = "completed"
	InvocationFailed    InvocationStatus = "failed"
)

type Invocation struct {
	Key         string
	TaskID      string
	State       string
	Operation   string
	InputHash   string
	OutputHash  string
	Status      InvocationStatus
	Error       string
	CreatedAt   time.Time
	CompletedAt time.Time
}

func Key(parts ...string) string {
	normalized := strings.Join(parts, "\x00")
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

func Hash(parts ...string) string {
	return Key(parts...)
}
