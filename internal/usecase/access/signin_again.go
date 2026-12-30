package access

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	// samePress is how long a sign-in sent once more is the same one.
	samePress = 2 * time.Minute
	// A press's number is random: as long as one an app makes, at least.
	minPress, maxPress = 20, 64
)

// presses finds a sign-in whose answer got lost: browsers send a request
// again by themselves when its connection is cut. The session's token is made
// from the number of the press with a key only this process has, so the same
// press leads to the same device and nothing more has to be stored. After a
// restart, a repeat is a sign-in of its own.
type presses struct {
	key [32]byte
	// turn lets a repeat wait for the first to be stored. One server writes
	// to a database, so this is enough.
	turn sync.Mutex
}

func newPresses() *presses {
	p := &presses{}
	if _, err := rand.Read(p.key[:]); err != nil {
		panic("access: crypto/rand failed: " + err.Error())
	}
	return p
}

// token is the session token for a press by c, bound to all it is about;
// "" when c's app sent no usable number. proof is what was checked.
func (p *presses) token(c Client, account kernel.OwnerID, proof string) string {
	if len(c.Press) < minPress || len(c.Press) > maxPress {
		return ""
	}
	about, err := json.Marshal([]string{c.Press, string(account), proof, c.UserAgent, c.DeviceName})
	if err != nil {
		return ""
	}
	mac := hmac.New(sha256.New, p.key[:])
	mac.Write(about)
	return accessdomain.PrefixWebSession + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// newToken is the token for a browser that signs in now, or the device this
// very press signed in a moment ago.
func (s *Signin) newToken(ctx context.Context, r Repo, c Client, acct *Account, now time.Time) (string, *accessdomain.Device, error) {
	if c.token == "" {
		return kernel.NewSecret(accessdomain.PrefixWebSession), nil, nil
	}
	d, err := r.GetSigninDeviceByToken(ctx, kernel.HashSecret(c.token))
	switch {
	case kernel.Is(err, kernel.KindNotFound):
		return c.token, nil, nil
	case err != nil:
		return "", nil, err
	case d.Account == acct.ID && d.EndedAt == nil && now.Sub(d.CreatedAt) < samePress:
		return c.token, d, nil
	}
	return kernel.NewSecret(accessdomain.PrefixWebSession), nil, nil
}
