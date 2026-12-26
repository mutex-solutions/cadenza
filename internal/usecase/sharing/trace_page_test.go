package sharing_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// "Remove this page" on the page itself ends what the artifact's people see as
// much as Unpublish does, so it is in the trace too. The owner isn't told which
// admin did it. A page of another server's artifact is in no trace here.
func TestAPageRemovedOnThePageIsInTheTrace(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		must(t, p.Accounts.SetRole(ctx, p.ana, p.chi, account.RoleAdmin))
		want := []string{"agent version"}
		for _, by := range []struct {
			who  kernel.OwnerID
			line string
		}{{p.ana, "person page_removed"}, {p.chi, "server page_removed"}} {
			c := p.make(t, sharing.PublishInput{})
			want = append(want, "person page_made")
			if p.w == nil {
				want = append(want, by.line)
			}
			must(t, p.Sharing.RemovePublic(ctx, by.who, slugOf(c.Link)))
			wantKind(t, p.Sharing.RemovePublic(ctx, by.who, slugOf(c.Link)), kernel.KindNotFound, "removing it twice")
		}
		if did := p.words(t, p.svc, p.artifact); !slices.Equal(did, want) {
			t.Errorf("the trace: %q, want %q", did, want)
		}
	})
}
