package sharing

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
)

// A sender with no handle and no name (from before handles) gets a name
// that says where they are, never their email address.
func TestPersonViewFallsBackToTheServer(t *testing.T) {
	p := personView(sharingdomain.Profile{Owner: "o_1", Email: "ana@acme.dev"}, "cadenza.test", nil)
	if p.Name != "Someone on cadenza.test" || p.Handle != "" {
		t.Fatalf("no handle or name: %+v", p)
	}
	if p := personView(sharingdomain.Profile{Owner: "o_1", Handle: "ana"}, "cadenza.test", nil); p.Name != "" {
		t.Fatalf("a handle alone: %+v", p)
	}
}
