package sharingdomain

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestHostChecksItsAddressAndKey(t *testing.T) {
	h, err := NewHost("o", "", "https://cadenza.mutex.solutions/", PrefixHostKey+"x", now)
	if err != nil || h.Name != "Mutex" || h.URL != "https://cadenza.mutex.solutions" || !h.AgentsMayPublish || !h.Publishes {
		t.Fatalf("host: %+v %v", h, err)
	}
	for _, u := range []string{"ftp://x.y", "https://u:p@x.y", "https://x.y/path", "x.y", "https://x.y/?q=1"} {
		if _, err := HostURL(u); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
	if _, err := NewHost("o", "", "https://x.y", "cz_mk_machine", now); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a machine key as host key: %v", err)
	}
	off := false
	if err := h.Apply(HostChange{AgentsMayPublish: &off}); err != nil || h.AgentsMayPublish {
		t.Fatalf("switch: %+v %v", h, err)
	}
	if !h.Named("mutex") || !h.Named(h.URL) || h.Named("other") {
		t.Fatal("an agent names a host by its name, address or id")
	}
}

func TestHostKeyTouch(t *testing.T) {
	k, secret, err := NewHostKey("o", " ", now)
	if err != nil || k.Label != "Another server" || k.KeyHash != kernel.HashSecret(secret) || !k.TouchDue(now) {
		t.Fatalf("key: %+v %v", k, err)
	}
	k.LastUsedAt = now
	if k.TouchDue(now.Add(TouchEvery/2)) || !k.TouchDue(now.Add(TouchEvery)) {
		t.Fatal("touch at most once a minute")
	}
}
