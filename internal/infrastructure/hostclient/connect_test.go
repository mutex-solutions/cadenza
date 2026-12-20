package hostclient

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/safedial"
)

func TestResolveAPIRefusesWhatIsNotAWebAddress(t *testing.T) {
	c := New(nil, "test")
	for _, in := range []string{"not a url", "ftp://example.com", "https://"} {
		_, err := c.ResolveAPI(context.Background(), in)
		if err == nil || !strings.Contains(err.Error(), "isn't a web address") {
			t.Errorf("ResolveAPI(%q) = %v, want a web-address error", in, err)
		}
	}
}

func TestResolveAPISaysWhenAnAddressIsPrivate(t *testing.T) {
	c := New(safedial.Client(safedial.Options{}), "test")
	_, err := c.ResolveAPI(context.Background(), "http://127.0.0.1:1")
	if err == nil || !strings.Contains(err.Error(), "private network") {
		t.Fatalf("err = %v, want the private-network message", err)
	}
}
