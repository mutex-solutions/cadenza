package sharingdomain

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestInviteRules(t *testing.T) {
	if err := (InviteRules{}).Check("a@b.co", InvitesPerDay, InvitesPerDay); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("daily limit: %v", err)
	}
	r := InviteRules{Domains: []string{"acme.com"}}
	if err := r.Check("a@acme.com", 0, InvitesPerDay); err != nil {
		t.Fatal(err)
	}
	if err := r.Check("a@evil.com", 0, InvitesPerDay); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("other domain: %v", err)
	}
	inv, token := NewInvite("mai", "a@acme.com", "c", now)
	if inv.TokenHash != kernel.HashSecret(token) || !inv.Open(now) || inv.Open(now.Add(InviteTTL)) {
		t.Fatalf("invite: %+v", inv)
	}
}
