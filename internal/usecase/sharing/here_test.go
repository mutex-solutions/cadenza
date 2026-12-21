package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A Public server's own person publishes a public link on it, updates the
// copy and removes it, with no network between: the server is its own host.
func TestPublishHereMakesAPublicLinkOnThisServer(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	if h.Name != "cadenza.test" {
		t.Fatalf("host %q, want it named after this server's address", h.Name)
	}
	c, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if !strings.HasPrefix(c.Link, f.BaseURL+"/p/") {
		t.Fatalf("link %q, want one on this server", c.Link)
	}
	f.publish(t, f.artifact)
	if _, err := f.Sharing.UpdateCopy(ctx, f.ana, c.ID); err != nil {
		t.Fatalf("update: %v", err)
	}
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, c.ID))
}
