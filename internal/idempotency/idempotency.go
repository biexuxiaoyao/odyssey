package idempotency

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

type Invocation struct {
	Key        string
	InputHash  string
	OutputHash string
	Status     string
}

func Key(parts ...string) string {
	normalized := strings.Join(parts, "\x00")
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}
