package sharingdomain

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Names are counted in characters, as the apps count them while you type:
// Vietnamese letters are two or three bytes each.
func TestNamesAreCountedInCharacters(t *testing.T) {
	for what, c := range map[string]struct {
		limit int
		set   func(name string) error
	}{
		"your name": {80, func(name string) error {
			p := DefaultProfile("o")
			return p.Apply(ProfileChange{Name: &name})
		}},
		"a host": {40, func(name string) error {
			_, err := NewHost("o", name, "https://b.example", PrefixHostKey+"x", time.Time{}, false)
			return err
		}},
		"a host key": {80, func(name string) error {
			_, err := HostKeyLabel(name)
			return err
		}},
	} {
		name := strings.Repeat("ế", c.limit)
		if err := c.set(name); err != nil {
			t.Errorf("%s with %d characters: %v", what, c.limit, err)
		}
		if err := c.set(name + "ế"); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s with %d characters: %v", what, c.limit+1, err)
		}
	}
}
