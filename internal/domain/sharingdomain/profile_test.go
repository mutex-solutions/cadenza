package sharingdomain

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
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

func TestProfileNameIsPlainTextOnOneLine(t *testing.T) {
	p := DefaultProfile("o")
	for _, name := range []string{"Mai\r\nTran", "Mai\tTran", "\u202eMai", "Mai\u2066Tran"} {
		if err := p.Apply(ProfileChange{Name: &name}); !kernel.Is(err, kernel.KindInvalid) || p.Name != "" {
			t.Errorf("%q: %v, name %q", name, err, p.Name)
		}
	}
	name := " Mai Trần\n"
	if err := p.Apply(ProfileChange{Name: &name}); err != nil || p.Name != "Mai Trần" {
		t.Fatalf("name %q: %v", p.Name, err)
	}
	p.Name = "Mai\r\n\r\nTran\u202e" // stored before names were checked
	if p.Label() != "Mai Tran" {
		t.Fatalf("label: %q", p.Label())
	}
}
