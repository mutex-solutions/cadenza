package sharing_test

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// slowSource answers what it can do when the test says so.
type slowSource struct {
	sharing.PageRemote
	countingRemote
	calls  atomic.Int32
	open   atomic.Int32
	answer chan struct{}
}

func (r *slowSource) Can(ctx context.Context, _ sharing.Conn) (sharing.ShareHostCan, error) {
	r.calls.Add(1)
	r.open.Add(1)
	defer r.open.Add(-1)
	select {
	case <-r.answer:
		return sharing.ShareHostCan{Tell: true}, nil
	case <-ctx.Done():
		return sharing.ShareHostCan{}, ctx.Err()
	}
}

// One account's questions wait for each other once four are open; another
// account's don't wait for them, and one nobody waits for leaves the queue.
func TestAFewQuestionsToSourcesAreOpenAtOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setupOn(t, testkit.New(t))
		source := &slowSource{answer: make(chan struct{})}
		svc := testService(f, f.Store.Sharing(), source)
		add := func(owner kernel.OwnerID) string {
			h, err := f.Sharing.AddHost(ctx, owner, sharing.ShareHostInput{Name: "Team", URL: linkHost, Key: sharingdomain.PrefixHostKey + string(owner)})
			must(t, err)
			return h.ID
		}
		hosts := map[kernel.OwnerID]string{f.ana: add(f.ana), f.bao: add(f.bao)}
		answered := make(chan error, 16)
		ask := func(c context.Context, owner kernel.OwnerID) {
			go func() {
				_, err := svc.HostCan(c, owner, hosts[owner])
				answered <- err
			}()
		}
		wantOpen := func(what string, want int32) {
			t.Helper()
			synctest.Wait()
			if n := source.open.Load(); n != want {
				t.Errorf("%s: %d questions are open, want %d", what, n, want)
			}
		}
		for range 7 {
			ask(ctx, f.ana)
		}
		wantOpen("seven of one account", 4)
		ask(ctx, f.bao)
		wantOpen("and one of another", 5)
		leaves, cancel := context.WithCancel(ctx)
		ask(leaves, f.ana)
		synctest.Wait()
		cancel()
		if err := <-answered; !kernel.Is(err, kernel.KindUnavailable) {
			t.Errorf("one that left: %v", err)
		}
		close(source.answer)
		for range 8 {
			must(t, <-answered)
		}
		wantOpen("all answered", 0)
	})
}

// A pending connection and a copy already sent can both be shown without a
// fresh answer. They share the account's minute with other source questions.
func TestSourceQuestionsShareAMinute(t *testing.T) {
	f, home, _, host := twoServers(t)
	in := sharing.SendInput{HostID: host.ID, To: "@bao", SendID: "send-0001"}
	first, err := home.Send(ctx, f.ana, f.artifact, in)
	must(t, err)
	f.Sharing.FinishMail()
	source := &slowSource{answer: make(chan struct{})}
	close(source.answer)
	link := &codeLink{to: f.Sharing}
	svc := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, Remote: source,
		Connector: link, Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: "https://home.test", AllowLoopback: true})
	start, err := svc.StartConnection(ctx, f.ana, teamURL, "Home")
	must(t, err)
	check := func(want string) {
		t.Helper()
		status, err := svc.ConnectionStatus(ctx, f.ana, start.ID)
		must(t, err)
		if status.Status != want {
			t.Errorf("connection: %s, want %s", status.Status, want)
		}
		again, err := svc.Send(ctx, f.ana, f.artifact, in)
		must(t, err)
		if again.ID != first.ID || again.State != first.State {
			t.Errorf("copy: %+v, want %+v", again, first)
		}
	}
	f.Clock.Advance(time.Minute) // connecting also asked the source
	for range 58 {
		_, err := svc.HostCan(ctx, f.ana, host.ID)
		must(t, err)
	}
	check(sharing.ConnPending)
	if link.polls.Load() != 1 || source.calls.Load() != 59 {
		t.Fatalf("first check: %d polls, %d questions", link.polls.Load(), source.calls.Load())
	}
	_, err = f.Sharing.ApproveConnection(ctx, f.ana, "ana", start.Code)
	must(t, err)
	check(sharing.ConnPending)
	if link.polls.Load() != 1 || source.calls.Load() != 59 {
		t.Errorf("after sixty: %d polls, %d questions", link.polls.Load(), source.calls.Load())
	}
	f.Clock.Advance(time.Minute)
	check(sharing.ConnConnected)
	if link.polls.Load() != 2 || source.calls.Load() != 60 {
		t.Errorf("next minute: %d polls, %d questions", link.polls.Load(), source.calls.Load())
	}
}

func TestEachRemoteChangeCountsOnce(t *testing.T) {
	f, home, w, h := twoServers(t)
	page := published{fixture: f, svc: home, host: h.ID, w: w}.make(t, sharing.PublishInput{})
	for range sharing.HostAsksPerMinute - 2 {
		_, err := home.HostCan(ctx, f.ana, h.ID)
		must(t, err)
	}
	_, err := home.RenewPage(ctx, f.ana, page.ID, page.Link)
	must(t, err)
	_, err = home.SetPage(ctx, f.ana, page.ID, sharing.CopySetInput{On: new(true)})
	wantKind(t, err, kernel.KindRateLimited, "switch once the minute is spent")
	_, err = home.UpdateCopy(ctx, f.ana, page.ID)
	wantKind(t, err, kernel.KindRateLimited, "update")
	_, err = home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	wantKind(t, err, kernel.KindRateLimited, "publish")
	_, err = home.Send(ctx, f.ana, f.artifact, sharing.SendInput{HostID: h.ID, To: "@bao", SendID: "send-test1"})
	wantKind(t, err, kernel.KindRateLimited, "send")
	_, err = home.CopyLink(ctx, f.ana, f.artifact, sharing.CopyLinkInput{HostID: h.ID, SendID: "link-test1"})
	wantKind(t, err, kernel.KindRateLimited, "link")
	must(t, home.RemoveCopy(ctx, f.ana, page.ID))
}

func TestUnpublishingSeveralPagesCountsOnce(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	p.canvas(t)
	p.make(t, sharing.PublishInput{})
	p.make(t, sharing.PublishInput{})
	for range sharing.HostAsksPerMinute - 3 {
		_, err := home.HostCan(ctx, f.ana, h.ID)
		must(t, err)
	}
	other := p.make(t, sharing.PublishInput{})
	for range 119 {
		_, err := home.SetPage(ctx, f.ana, other.ID, sharing.CopySetInput{On: new(false)})
		must(t, err)
	}
	if n := len(p.unpublish(t).Closed); n != 2 {
		t.Fatalf("closed %d pages, want both", n)
	}
	_, err := home.SetPage(ctx, f.ana, other.ID, sharing.CopySetInput{On: new(false)})
	wantKind(t, err, kernel.KindRateLimited, "after closing both")
}
