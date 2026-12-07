package skins

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

// The key must be the same in every PI Launcher build, or games started by
// different launchers stop accepting each other's skins.
func TestSharedKey(t *testing.T) {
	start := time.Now()
	k, err := sharedKey()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("made in %v", time.Since(start))
	if k.N.BitLen() != 2048 {
		t.Fatalf("%d bits", k.N.BitLen())
	}
	h := sha256.Sum256(k.N.Bytes())
	if got := hex.EncodeToString(h[:]); got != "2fd607eef38da02873bd76bc860e219dc42965c869fa4c53b3345d0754902d9c" {
		t.Fatalf("the key changed: modulus sha256 %s", got)
	}
}
