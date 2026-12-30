package sharing_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// countedReaders counts the questions who accepted a copy.
type countedReaders struct {
	*across
	asked atomic.Int32
}

func (r *countedReaders) Readers(ctx context.Context, c sharing.Conn, id, after string) (sharing.CopyReaders, error) {
	r.asked.Add(1)
	return r.across.Readers(ctx, c, id, after)
}

// countedPages counts the looks at pages.
type countedPages struct {
	err   error
	state sharing.LinkState
	asked atomic.Int32
}

func (p *countedPages) CheckLink(context.Context, string, string) (sharing.LinkState, error) {
	p.asked.Add(1)
	return p.state, p.err
}

// Who accepted a copy is asked of another server as often as anything else is;
// this server answers for its own copies every time.
func TestWhoAcceptedSharesTheMinuteOfQuestions(t *testing.T) {
	f, _, w, h := twoServers(t)
	source := &countedReaders{across: w}
	home := testService(f, f.Store.Sharing(), source)
	away := published{fixture: f, svc: home, host: h.ID, w: w}
	c := away.link(t, sharing.CopyLinkInput{})
	f.Clock.Advance(time.Minute) // making it asked too
	for range sharing.HostAsksPerMinute {
		away.readers(t, c.ID)
	}
	_, err := home.CopyReaders(ctx, f.ana, c.ID, "")
	wantKind(t, err, kernel.KindRateLimited, "one question more")
	if n := source.asked.Load(); n != sharing.HostAsksPerMinute {
		t.Errorf("the source was asked %d times, want %d", n, sharing.HostAsksPerMinute)
	}
	f.Clock.Advance(time.Minute)
	away.readers(t, c.ID)

	own, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	here := published{fixture: f, svc: f.Sharing, host: own.ID}
	c = here.link(t, sharing.CopyLinkInput{})
	for range sharing.HostAsksPerMinute + 1 {
		here.readers(t, c.ID)
	}
}

// Share asks about copies that are down within the same minute, and lists them
// as last known once it is spent.
func TestShareListsWhatIsKnownOnceTheMinuteIsSpent(t *testing.T) {
	for _, away := range []bool{true, false} {
		t.Run(fmt.Sprintf("away=%t", away), func(t *testing.T) { checkListingMinute(t, away) })
	}
}

func checkListingMinute(t *testing.T, away bool) {
	const copies = 30
	f, _, w, h := twoServers(t)
	for i := range copies {
		sent := sharingdomain.NewSent(sharingdomain.Original{Owner: f.ana, ArtifactID: f.artifact, Title: "Plan", Version: 1},
			sharingdomain.AudiencePublic, false, f.Clock.Now())
		sent.HostID, sent.RemoteID, sent.Link = fmt.Sprint("h_", i), fmt.Sprint("c_", i), fmt.Sprint("https://elsewhere.test/p/", i)
		must(t, f.Store.Sharing().CreateSent(ctx, sent))
		must(t, f.Store.Sharing().SetSentTakenDown(ctx, f.ana, sent.ID, true))
	}
	pages := &countedPages{state: sharing.LinkTakenDown}
	want := int32(copies)
	if away {
		pages.err = kernel.Unavailable("away")
		want = 1
	}
	home := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, LinkChecker: pages, Remote: w,
		Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL})
	down := func() (n int) {
		t.Helper()
		for _, c := range copiesOf(t, home, f) {
			if c.State == sharingdomain.CopyTakenDown {
				n++
			}
		}
		return n
	}
	for range 10 {
		if n := down(); n != copies {
			t.Fatalf("%d copies are listed as down, want %d", n, copies)
		}
	}
	if n := pages.asked.Load(); n != want {
		t.Errorf("asked the address %d times, want %d", n, want)
	}
	for range sharing.HostAsksPerMinute {
		_, err := home.HostCan(ctx, f.ana, h.ID)
		must(t, err)
	}
	pages.err = nil
	pages.state = sharing.LinkUp
	if n := down(); n != copies {
		t.Errorf("with the minute spent %d copies are listed as down, want %d", n, copies)
	}
	f.Clock.Advance(time.Minute)
	if n := down(); n != 0 {
		t.Errorf("a minute later %d copies are still listed as down", n)
	}
}

// A copy by link this server holds is looked up here, so it reads as before at
// once, however much was asked elsewhere.
func TestACopyHeldHereIsListedAsItIsOnceTheMinuteIsSpent(t *testing.T) {
	f, _, w, h := twoServers(t)
	svc := testService(f, f.Store.Sharing(), w)
	own, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	c := published{fixture: f, svc: f.Sharing, host: own.ID}.link(t, sharing.CopyLinkInput{})
	must(t, f.Store.Sharing().SetSentTakenDown(ctx, f.ana, c.ID, true))
	for range sharing.HostAsksPerMinute {
		_, err := svc.HostCan(ctx, f.ana, h.ID)
		must(t, err)
	}
	_, err = svc.HostCan(ctx, f.ana, h.ID)
	wantKind(t, err, kernel.KindRateLimited, "one question more")
	if got := copiesOf(t, svc, f)[0].State; got != sharingdomain.CopySent {
		t.Errorf("listed as %s, want %s", got, sharingdomain.CopySent)
	}
}
