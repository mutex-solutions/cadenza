package sharingdomain

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestProfileApply(t *testing.T) {
	p := DefaultProfile("o")
	e, bad, seen := "Mai@Example.com", "everyone", true
	if err := p.Apply(ProfileChange{Email: &e, Seen: &seen}); err != nil || p.Email != "mai@example.com" || !p.Asked {
		t.Fatalf("apply: %+v %v", p, err)
	}
	if err := p.Apply(ProfileChange{WhoCanSend: &bad}); err == nil {
		t.Fatal("unknown who can send")
	}
	p.Handle = "mai"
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

func TestEmailNeedsASCII(t *testing.T) {
	for _, addr := range []string{"nguyễn@example.com", "a@việtnam.vn"} {
		if _, err := NormalEmail(addr); err == nil {
			t.Errorf("accepted %s", addr)
		}
	}
}

func TestAnEmailHasAtMost254Characters(t *testing.T) {
	const host = "@example.com"
	longest := strings.Repeat("a", 254-len(host)) + host
	p := DefaultProfile("o")
	if err := p.Apply(ProfileChange{Email: &longest}); err != nil || p.Email != longest {
		t.Fatalf("254 characters: %v", err)
	}
	for _, tooLong := range []string{"a" + longest, "<a" + longest + ">", strings.Repeat("a", 500_000) + host} {
		err := p.Apply(ProfileChange{Email: &tooLong})
		if !kernel.Is(err, kernel.KindInvalid) || len(err.Error()) > 200 || p.Email != longest {
			t.Errorf("%d characters: %.200v", len(tooLong), err)
		}
	}
}

func TestMailNameKeepsNamesAndSpacedInitials(t *testing.T) {
	for _, name := range []string{"Nguyễn Văn An", "ليلى", "J. R. R. Tolkien"} {
		if got := MailName(name); got != name {
			t.Errorf("MailName(%q) = %q", name, got)
		}
	}
	for _, name := range []string{"Dr.No", "Node.js fan", "evil。com", "evil．com.", "evil｡com:443"} {
		if got := MailName(name); got != "" {
			t.Errorf("MailName(%q) = %q", name, got)
		}
	}
}
