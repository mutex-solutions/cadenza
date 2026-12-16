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
	wantKind(t, err, kernel.KindForbidden)
	if _, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: "2001:db8:1:3::1"}, "correct horse battery"); err != nil {
		t.Fatalf("another /64 still signs in: %v", err)
	}
}

// Wrong sign-ins are capped per account across addresses, so rotating
// addresses cannot guess an account without bound.
func TestSignInFailuresCapPerAccountAcrossAddresses(t *testing.T) {
	e := newSigninEnv(t)
	for i := range 10 {
		_, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: fmt.Sprintf("198.51.100.%d", i+1)}, "wrong horse battery")
		wantKind(t, err, kernel.KindUnauthorized)
	}
	_, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: "203.0.113.50"}, "correct horse battery")
	wantKind(t, err, kernel.KindForbidden)
	e.Clock.Advance(10 * time.Minute)
	if _, _, err := e.sg.PasswordLogin(ctx, access.Client{IP: "203.0.113.50"}, "correct horse battery"); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}
