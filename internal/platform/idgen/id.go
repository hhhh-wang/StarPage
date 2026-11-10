package idgen

import (
	"crypto/rand"
	"encoding/hex"
)

// New returns a compact, prefixed identifier that is safe to expose in URLs.
func New(prefix string) string {
	var buf [9]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("idgen: crypto/rand unavailable")
	}
	return prefix + "_" + hex.EncodeToString(buf[:])
}
