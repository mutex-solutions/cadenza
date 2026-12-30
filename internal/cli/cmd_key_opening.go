//go:build linux || darwin

package cli

import (
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/mlkem"
	"crypto/rand"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/gokeys"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/memory"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// opening is the key that opens one answer. Between its two uses only its
// seeds are kept, as the values are: in locked memory where there is some.
type opening struct {
	locked keylocal.Secret // nil where memory can't be locked
	seeds  []byte          // for ML-KEM and then for X25519, the two halves of X-Wing
}

func newOpening() *opening {
	o := &opening{}
	const size = mlkem.SeedSize + 32
	if s, err := memory.New(size); err == nil {
		o.locked, o.seeds = s, s.Bytes()
	} else {
		o.seeds = make([]byte, size)
	}
	rand.Read(o.seeds)
	return o
}

func (o *opening) wipe() {
	clear(o.seeds)
	if o.locked != nil {
		o.locked.Wipe()
	}
	o.seeds, o.locked = nil, nil
}

// use makes the key for as long as f takes.
func (o *opening) use(f func(hpke.PrivateKey) error) error {
	pq, err := mlkem.NewDecapsulationKey768(o.seeds[:mlkem.SeedSize])
	if err != nil {
		return err
	}
	defer gokeys.WipeMLKEM(pq)
	x, err := ecdh.X25519().NewPrivateKey(o.seeds[mlkem.SeedSize:])
	if err != nil {
		return err
	}
	defer gokeys.WipeX25519(x)
	key, err := hpke.NewHybridPrivateKey(pq, x)
	if err != nil {
		return err
	}
	return f(key)
}

// public is what the person's device seals for.
func (o *opening) public() (pub []byte, err error) {
	err = o.use(func(key hpke.PrivateKey) error { pub = key.PublicKey().Bytes(); return nil })
	return pub, err
}

func (o *opening) open(into [][]byte, body, sealed []byte, d w.Duration) (values [][]byte, answered int64, err error) {
	err = o.use(func(key hpke.PrivateKey) error {
		values, answered, err = w.Open(into, key, body, sealed, d)
		return err
	})
	return values, answered, err
}

// The request and the poll start on the clock that includes sleep. Neither
// waiting for an answer nor sleeping extends a grant. The phone clock is
// checked against the server's once, never used to measure elapsed time.
func (h *keeper) setLimit(state w.State, start, sent time.Duration, answered int64) bool {
	r := &h.plan
	h.once = state.Duration == w.Once
	now := h.clock.Awake()
	if !state.Duration.Valid() || state.Duration > r.Duration || state.Remaining <= 0 {
		return false
	}
	if now < sent || sent < start || now-start >= time.Duration(r.Deadline-r.Asked)*time.Second {
		return false
	}
	left := sent + time.Duration(state.Remaining)*time.Second
	switch {
	case !h.once:
		h.deadline = min(left, start+time.Duration(state.Duration)*time.Second)
		h.until = h.clock.Now().Add(h.deadline - now).Unix()
	case r.Fields[0].Kind == w.OTP:
		given := state.Until - w.OTPUseSeconds
		const slack = 120 // seconds, as for a computer signing a request
		if state.Until <= 0 || given < answered-slack || given > answered+slack {
			return false
		}
		h.deadline = min(left, sent+w.OTPUseSeconds*time.Second)
	default: // a minute to start
		h.deadline = min(left, sent+time.Minute)
	}
	h.automatic = min(h.deadline, sent+time.Minute)
	return now < h.deadline
}
