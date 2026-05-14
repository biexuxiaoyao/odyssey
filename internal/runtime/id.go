package runtime

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

type RandomIDGenerator struct{}

func (RandomIDGenerator) NewID(prefix string) string {
	var bytes [8]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		panic(err)
	}
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(bytes[:]))
}
