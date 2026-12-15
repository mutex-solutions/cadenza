package sharingdomain

import (
	"testing"
)

func TestProfileApply(t *testing.T) {
	p := DefaultProfile("o")
	h, e, bad := "@Mai", "Mai@Example.com", "everyone"
	if err := p.Apply(ProfileChange{Handle: &h}); err == nil {
		t.Fatal("uppercase handle")
	}
	h = "@mai"
	if err := p.Apply(ProfileChange{Handle: &h, Email: &e}); err != nil || p.Handle != "mai" || p.Email != "mai@example.com" {
		t.Fatalf("apply: %+v %v", p, err)
	}
	if err := p.Apply(ProfileChange{WhoCanSend: &bad}); err == nil {
		t.Fatal("unknown who can send")
	}
	if p.Label() != "@mai" {
		t.Fatalf("label: %q", p.Label())
	}
}
