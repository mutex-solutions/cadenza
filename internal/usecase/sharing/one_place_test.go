package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Naming two places is another mistake than naming none.
func TestSharingToTwoPlacesSaysToChooseOne(t *testing.T) {
	f := setup(t)
	for in, want := range map[sharing.AgentShareInput]string{
		{}:                              "say where to share it",
		{To: "Mutex", ToPerson: "@bao"}: "choose only one place",
	} {
		_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, in)
		wantKind(t, err, kernel.KindInvalid, want)
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want %q", in, err, want)
		}
	}
}
