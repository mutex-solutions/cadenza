package sharing_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// shut runs fn for each way a page stops opening: its switch and its end.
func shut(t *testing.T, fn func(t *testing.T, p published, c sharing.SentCopy, shut func())) {
	for name, close := range map[string]func(t *testing.T, p published, id string){
		"off":   func(t *testing.T, p published, id string) { p.set(t, id, sharing.CopySetInput{On: new(false)}) },
		"ended": func(_ *testing.T, p published, _ string) { p.Clock.Advance(2 * time.Hour) },
	} {
		t.Run(name, func(t *testing.T) {
			eachPlace(t, func(t *testing.T, p published) {
				c := p.make(t, sharing.PublishInput{EndsAt: kernel.Millis(p.Clock.Now().Add(time.Hour))})
				fn(t, p, c, func() { close(t, p, c.ID) })
			})
		})
	}
}

func TestAPageThatDoesNotOpenHasNoTitleInLists(t *testing.T) {
	shut(t, func(t *testing.T, p published, c sharing.SentCopy, shut func()) {
		must(t, p.Sharing.Always(ctx, p.bao, string(p.ana), true))
		p.tell(t, c.ID, "@bao")
		if got := p.pages(t, p.bao); len(got) != 1 || got[0].Title != "Plan" || got[0].Link != c.Link {
			t.Fatalf("while it opens: %+v", got)
		}
		shut()
		got := p.pages(t, p.bao)
		if len(got) != 1 || got[0].State != sharingdomain.ShareAccepted || got[0].Title+got[0].Link != "" || got[0].Version != 0 {
			t.Errorf("listed: %+v", got)
		}
		if info, err := p.Sharing.DescribeShared(ctx, p.bao, got[0].ID); !kernel.HasReason(err, kernel.ReasonOff) {
			t.Errorf("a notification about it: %+v %v", info, err)
		}
	})
}

func TestAnsweringAPageThatDoesNotOpenShowsNoTitle(t *testing.T) {
	shut(t, func(t *testing.T, p published, c sharing.SentCopy, shut func()) {
		p.tell(t, c.ID, "@bao")
		id := p.pages(t, p.bao)[0].ID
		shut()
		none := func(when string, it sharing.SharedItem, err error) {
			t.Helper()
			must(t, err)
			if it.Title+it.Link != "" || it.Version != 0 {
				t.Errorf("%s: %+v", when, it)
			}
		}
		it, err := p.Sharing.Decide(ctx, p.bao, id, sharingdomain.ShareAcceptOnce)
		none("accepted", it, err)
		must(t, p.Sharing.RemoveShared(ctx, p.bao, id))
		it, err = p.Sharing.Undo(ctx, p.bao, id)
		none("removed and back", it, err)
	})
}

// A takedown of a file is of its address on the page, so the page keeps its
// own until the report is answered.
func TestAPageWithAFileThatWasTakenDownGetsNoNewAddress(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		down := "/p/" + slugOf(c.Link) + "/files/" + p.file.SHA256
		p.Sharing.UseTakedowns(func(link string) bool { return strings.HasSuffix(link, down) })
		_, err := p.svc.RenewPage(ctx, p.ana, c.ID, "")
		wantKind(t, err, kernel.KindConflict, "a new address while a file is down")
		p.Sharing.UseTakedowns(func(string) bool { return false })
		if n, err := p.svc.RenewPage(ctx, p.ana, c.ID, ""); err != nil || n.Link == c.Link {
			t.Errorf("after the file is back: %+v %v", n, err)
		}
	})
}

// The same for a copy by link: its door gets no new address meanwhile.
func TestACopyByLinkWithAFileThatWasTakenDownGetsNoNewAddress(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		p.Sharing.UseTakedowns(func(link string) bool { return strings.HasSuffix(link, "/files/"+p.file.SHA256) })
		_, err := p.svc.RenewPage(ctx, p.ana, c.ID, c.Link)
		wantKind(t, err, kernel.KindConflict, "a new link while a file is down")
		p.Sharing.UseTakedowns(func(string) bool { return false })
		if n, err := p.svc.RenewPage(ctx, p.ana, c.ID, c.Link); err != nil || n.Link == c.Link {
			t.Errorf("after the file is back: %+v %v", n, err)
		}
	})
}
