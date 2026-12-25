package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The answer to a send is lost, an admin takes the copy down, and the sender
// sends it again: their list says that it is down, not "sent".
func TestSendingAgainAfterALostAnswerSaysTakenDown(t *testing.T) {
	f, home, w, host := twoServers(t)
	in := sharing.SendInput{To: "@chi", HostID: host.ID}
	w.lose = 1
	_, err := home.Send(ctx, f.ana, f.artifact, in)
	wantKind(t, err, kernel.KindUnavailable, "a send whose answer was lost")
	c, err := f.Store.Sharing().GetCopy(ctx, f.shared(t, f.chi)[0].ID)
	must(t, err)
	f.takeDown(t, f.BaseURL+"/s/"+c.Slug)

	_, err = home.Send(ctx, f.ana, f.artifact, in)
	must(t, err)
	if got := copiesOf(t, home, f); len(got) != 1 || got[0].State != sharingdomain.CopyTakenDown {
		t.Fatalf("the sender's list: %+v", got)
	}
}
