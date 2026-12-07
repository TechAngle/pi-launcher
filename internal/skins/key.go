package skins

import (
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math/big"
	"sync"
)

// sharedKey is the key the skin server signs textures with. Every PI
// Launcher makes the same one from a fixed seed, so a game started by one PI
// Launcher accepts the textures another one signed: a LAN host passes the
// skins of the players who join on to everyone in the world. It protects
// nothing (all players are offline); it only satisfies the game's signature
// check. Making it takes a moment, once per launcher run.
var sharedKey = sync.OnceValues(func() (*rsa.PrivateKey, error) {
	r := &seeded{seed: sha256.Sum256([]byte("PI Launcher shared skin key, version 1"))}
	e := big.NewInt(65537)
	one := big.NewInt(1)
	for range 100 {
		p, q := r.prime(1024), r.prime(1024)
		if p.Cmp(q) == 0 {
			continue
		}
		phi := new(big.Int).Mul(new(big.Int).Sub(p, one), new(big.Int).Sub(q, one))
		d := new(big.Int).ModInverse(e, phi)
		if d == nil {
			continue // e and phi share a factor
		}
		k := &rsa.PrivateKey{
			PublicKey: rsa.PublicKey{N: new(big.Int).Mul(p, q), E: 65537},
			D:         d,
			Primes:    []*big.Int{p, q},
		}
		if err := k.Validate(); err != nil {
			return nil, err
		}
		k.Precompute()
		return k, nil
	}
	return nil, errors.New("skins: can't make the signing key")
})

// seeded is a deterministic byte stream: SHA-256 of the seed and a counter.
type seeded struct {
	seed [32]byte
	n    uint64
}

func (s *seeded) read(b []byte) {
	for len(b) > 0 {
		var blk [40]byte
		copy(blk[:], s.seed[:])
		binary.BigEndian.PutUint64(blk[32:], s.n)
		s.n++
		h := sha256.Sum256(blk[:])
		b = b[copy(b, h[:]):]
	}
}

// prime returns the next prime of exactly bits bits from the stream.
func (s *seeded) prime(bits int) *big.Int {
	b := make([]byte, bits/8)
	p := new(big.Int)
	for {
		s.read(b)
		b[0] |= 0xC0 // the top two bits, so p·q has all 2·bits bits
		b[len(b)-1] |= 1
		p.SetBytes(b)
		if p.ProbablyPrime(20) {
			return p
		}
	}
}
