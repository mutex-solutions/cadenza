package access

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
)

type pairingDraws struct {
	Repo
	locked bool
	saved  string
}

func (r *pairingDraws) LockPairings(context.Context) error { r.locked = true; return nil }

func (r *pairingDraws) CountLivePairings(_ context.Context, code string, _ time.Time) (int, error) {
	if code == "AAA-BBB" {
		return 1, nil
	}
	return 0, nil
}

func (r *pairingDraws) CreatePairing(_ context.Context, p *accessdomain.Pairing) error {
	r.saved = p.Code
	return nil
}

func TestPairingDrawsAgainUnderLock(t *testing.T) {
	r := new(pairingDraws)
	codes := []string{"AAA-BBB", "BBB-CCC"}
	draw := func() string {
		if !r.locked {
			t.Error("code drawn before lock")
		}
		c := codes[0]
		codes = codes[1:]
		return c
	}
	if err := storePairing(t.Context(), r, &accessdomain.Pairing{}, PairOrigin{}, draw); err != nil {
		t.Fatal(err)
	}
	if r.saved != "BBB-CCC" {
		t.Error("stored the taken code")
	}
}
