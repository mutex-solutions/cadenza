package access_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// Addresses inside one IPv6 /64 share their sign-in backoff.
func TestSignInBackoffSharesAnIPv6Slash64(t *testing.T) {
	e := newSigninEnv(t)
	for range 3 {
		_, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: "2001:db8:1:2::1"}, "wrong horse battery")
		wantKind(t, err, kernel.KindUnauthorized)
	}
	_, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: "2001:db8:1:2::feed"}, "correct horse battery")
	wantKind(t, err, kernel.KindRateLimited)
	if _, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: "2001:db8:1:3::1"}, "correct horse battery"); err != nil {
		t.Fatalf("another /64 still signs in: %v", err)
	}
}

// A password flood from rotating addresses backs off for unknown addresses
// without locking out a known-good address.
func TestPasswordFloodDoesNotLockOutKnownAddress(t *testing.T) {
	e := newSigninEnv(t) // the owner already signed in from browser()'s address
	for i := range 10 {
		_, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: fmt.Sprintf("198.51.100.%d", i+1)}, "wrong horse battery")
		wantKind(t, err, kernel.KindUnauthorized)
	}
	_, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: "203.0.113.50"}, "correct horse battery")
	wantKind(t, err, kernel.KindRateLimited)
	if _, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery"); err != nil {
		t.Fatalf("a known address is exempt from the account-wide backoff: %v", err)
	}
}

// The account-wide password limit is a backoff, not a lockout: it ends and
// a correct password from a new address works again.
func TestAccountPasswordBackoffEnds(t *testing.T) {
	e := newSigninEnv(t)
	for i := range 10 {
		_, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: fmt.Sprintf("198.51.100.%d", i+1)}, "wrong horse battery")
		wantKind(t, err, kernel.KindUnauthorized)
	}
	fresh := access.Client{IP: "203.0.113.50"}
	_, _, err := e.sg.PasswordLogin(ctx, fresh, "correct horse battery")
	wantKind(t, err, kernel.KindRateLimited)
	e.Clock.Advance(time.Second)
	if _, _, err := e.sg.PasswordLogin(ctx, fresh, "correct horse battery"); err != nil {
		t.Fatalf("after the backoff: %v", err)
	}
}

// A password flood never blocks the owner's passkey.
func TestPasskeySignInSurvivesAPasswordFlood(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	for i := range 10 {
		_, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: fmt.Sprintf("198.51.100.%d", i+1)}, "wrong horse battery")
		wantKind(t, err, kernel.KindUnauthorized)
	}
	fresh := access.Client{IP: "203.0.113.77", UserAgent: "Mozilla/5.0 (X11; Linux x86_64) Firefox/140.0"}
	g, err := e.passkeyLogin(t, fresh)
	if err != nil || g.Device.Method != access.MethodPasskey {
		t.Fatalf("passkey sign-in after a password flood = %+v %v", g, err)
	}
}
