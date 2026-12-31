package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// anotherKey gives the host with this id a key made just now.
func (f *fixture) anotherKey(t *testing.T, home *sharing.Service, id string) sharing.ShareHost {
	t.Helper()
	key, err := f.Sharing.AddHostKey(ctx, f.ana, "Replacement")
	must(t, err)
	h, err := home.SetHost(ctx, f.ana, id, sharing.ShareHostSettings{Key: &key.Key})
	must(t, err)
	return h
}

// onHost are the copies listed on the host with this id.
func onHost(t *testing.T, f *fixture, home *sharing.Service, id string) []sharing.SentCopy {
	t.Helper()
	list, err := home.Hosts(ctx, f.ana)
	must(t, err)
	for _, h := range list.Hosts {
		if h.ID == id {
			return h.Copies
		}
	}
	t.Fatalf("no source %s in %+v", id, list.Hosts)
	return nil
}

// What was chosen for a connection doesn't go out over the one that took its
// place, which has the same name and address.
func TestAnotherHostKeyMakesAnotherConnection(t *testing.T) {
	f, home, w, host := twoServers(t)
	key, err := f.Sharing.AddHostKey(ctx, f.ana, "First")
	must(t, err)
	old, err := home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{Key: &key.Key})
	must(t, err)
	page, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: old.ID})
	must(t, err)
	same, err := home.SetHost(ctx, f.ana, old.ID, sharing.ShareHostSettings{Key: &key.Key, Name: new("Team")})
	must(t, err)
	if same.ID != old.ID {
		t.Fatal("the same key made another connection")
	}

	now := f.anotherKey(t, home, old.ID)
	if now.ID == old.ID || now.Name != old.Name || now.URL != old.URL || now.CreatedAt != old.CreatedAt {
		t.Fatalf("connected again as %+v, before %+v", now, old)
	}
	asked := len(w.sentIDs)
	_, err = home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: old.ID})
	wantKind(t, err, kernel.KindNotFound, "a page for the connection before")
	_, err = home.Send(ctx, f.ana, f.artifact, sharing.SendInput{HostID: old.ID, To: "@bao"})
	wantKind(t, err, kernel.KindNotFound, "a copy for the connection before")
	_, err = home.CopyLink(ctx, f.ana, f.artifact, sharing.CopyLinkInput{HostID: old.ID, SendID: "press-0001"})
	wantKind(t, err, kernel.KindNotFound, "a link for the connection before")
	if len(w.sentIDs) != asked {
		t.Fatal("something went out over the connection that took its place")
	}

	// The page stays listed there, and the key it was made with still reaches it.
	if c := onHost(t, f, home, now.ID); len(c) != 1 || c[0].ID != page.ID {
		t.Fatalf("listed there: %+v, want the page", c)
	}
	_, err = home.SetHost(ctx, f.ana, now.ID, sharing.ShareHostSettings{Key: &key.Key})
	must(t, err)
	_, err = home.UpdateCopy(ctx, f.ana, page.ID)
	must(t, err)
	must(t, home.RemoveCopy(ctx, f.ana, page.ID))
	if f.pageUp(page.Link) {
		t.Fatal("the page is up after it was unpublished")
	}
}

// An agent's request the owner was shown for the connection before closes, and
// the agent can ask again. The owner's no stands for the new one too.
func TestAnotherHostKeyClosesWaitingRequests(t *testing.T) {
	f, home, _, host := twoServers(t)
	_, err := home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{AgentsMayPublish: new(false)})
	must(t, err)
	ask := func(in sharing.AgentShareInput) sharing.AgentShareOutput {
		t.Helper()
		out, err := home.AgentShare(ctx, f.agent, f.artifact, in)
		must(t, err)
		if out.Status != sharingdomain.ShareWaiting {
			t.Fatalf("asked: %+v", out)
		}
		return out
	}
	page, send := sharing.AgentShareInput{To: "Team"}, sharing.AgentShareInput{ToPerson: "@bao", Host: "Team"}
	denied := ask(page)
	_, err = home.DecidePublish(ctx, f.ana, denied.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny})
	must(t, err)
	f.Clock.Advance(sharingdomain.UndoWindow)
	waiting := ask(send)

	now := f.anotherKey(t, home, host.ID)
	_, err = home.DecidePublish(ctx, f.ana, waiting.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	wantKind(t, err, kernel.KindConflict, "a yes to what was shown before")
	_, err = home.PublishRequestState(ctx, f.agent, waiting.RequestID)
	wantKind(t, err, kernel.KindNotFound, "the request that closed")
	if again := ask(send); again.RequestID == waiting.RequestID {
		t.Fatal("asking again found the request that closed")
	}
	_, err = home.SetHost(ctx, f.ana, now.ID, sharing.ShareHostSettings{AgentsMayPublish: new(true)})
	must(t, err)
	if out, err := home.AgentShare(ctx, f.agent, f.artifact, page); err == nil && out.Status == sharingdomain.SharePublished {
		t.Fatal("an agent published what the owner had refused")
	}
}

// The key changes while an allowed page is on its way: nothing goes out, and
// the request doesn't wait for a connection that is gone.
func TestAnotherHostKeyClosesARequestBeingAllowed(t *testing.T) {
	f, home, w, host := twoServers(t)
	_, err := home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{AgentsMayPublish: new(false)})
	must(t, err)
	out, err := home.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "Team"})
	must(t, err)
	w.beforeAnswer = func() {
		w.beforeAnswer = nil
		f.anotherKey(t, home, host.ID)
	}
	_, err = home.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	wantKind(t, err, kernel.KindConflict, "a yes while the key changed")
	if len(w.sentIDs) != 0 {
		t.Fatal("the page went out")
	}
	left, err := home.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(left.Requests) != 0 {
		t.Fatalf("still waiting: %+v", left.Requests)
	}
}

// A source from before copies kept their ids has made a page when the key
// changes, and its answer comes after: the page is listed where it belongs.
func TestAPageMadeWhileTheHostKeyChangesStaysListed(t *testing.T) {
	for name, deleted := range map[string]bool{"published": false, "deleted meanwhile": true} {
		t.Run(name, func(t *testing.T) {
			f, home, w, host := twoServers(t)
			w.old, w.arrived, w.hold = true, make(chan struct{}), make(chan struct{})
			done := make(chan error)
			go func() {
				_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
				done <- err
			}()
			<-w.arrived
			now := f.anotherKey(t, home, f.anotherKey(t, home, host.ID).ID)
			if deleted {
				must(t, f.Library.Delete(ctx, f.ana, f.artifact))
			}
			close(w.hold)
			if err := <-done; (err != nil) != deleted {
				t.Fatal(err)
			}
			if deleted {
				if heldPageUp(t, f, w) {
					t.Fatal("the page of a deleted artifact is up")
				}
			} else if c := onHost(t, f, home, now.ID); len(c) != 1 {
				t.Fatalf("listed there: %+v, want the page", c)
			}
		})
	}
}
