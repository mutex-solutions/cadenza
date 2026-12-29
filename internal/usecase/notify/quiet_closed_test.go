package notify_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The summary after quiet hours leaves out what was settled in them: requests
// that were answered or ran out, a copy that was taken back, a takedown that an
// admin undid, an agent's wish to share with somebody that was answered. What
// still stands is in it.
func TestSummaryLeavesOutWhatWasSettled(t *testing.T) {
	// Each makes one thing worth a notification and returns what settles it.
	things := map[string]func(*testing.T, *testkit.Env, kernel.OwnerID, library.Actor) (eventlogdomain.Event, func()){
		"access request":  accessAsked,
		"publish request": publishAsked,
		"copy":            copyArrived,
		"blocked copy":    copyBlocked,
		"takedown":        pageTakenDown,
		"mention":         mentionAsked,
	}
	for name, make := range things {
		for _, settled := range []bool{false, true} {
			t.Run(name+map[bool]string{false: " open", true: " settled"}[settled], func(t *testing.T) {
				e, owner, a := setup(t)
				ev, settle := make(t, e, owner, a)
				ev.Owner, ev.Seq, ev.At = owner, 5000, e.Clock.Now()
				set := notifydomain.DefaultPreferences()
				now := e.Clock.Now().UTC()
				set.Quiet = notifydomain.QuietHours{On: true, Start: now.Format("15:04"), End: now.Add(time.Hour).Format("15:04"), TimeZone: "UTC"}
				if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
					t.Fatal(err)
				}
				before := len(e.Push.Messages())
				if err := e.Notify.Handle(ctx, ev); err != nil {
					t.Fatal(err)
				}
				if held := logStatuses(t, e, owner)[notifydomain.StatusHeld]; held != 1 {
					t.Fatalf("%d held, want 1", held)
				}
				if settled {
					settle()
				}
				e.Clock.Advance(61 * time.Minute)
				if err := e.Notify.Tick(ctx); err != nil {
					t.Fatal(err)
				}
				got, want := len(e.Push.Messages())-before, 1
				if settled {
					want = 0
				}
				if got != want {
					t.Errorf("%d summaries, want %d: %+v", got, want, e.Push.Messages()[before:])
				}
				if held := logStatuses(t, e, owner)[notifydomain.StatusHeld]; held != 0 {
					t.Errorf("%d are still held", held)
				}
			})
		}
	}
}

func accessAsked(t *testing.T, e *testkit.Env, owner kernel.OwnerID, a library.Actor) (eventlogdomain.Event, func()) {
	show, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)}})
	if err != nil {
		t.Fatal(err)
	}
	_, asker := e.Session(t, e.Machine(t, "macbook"), "s2")
	req, err := e.Library.RequestAccess(ctx, asker, show.ThreadID, "", false)
	if err != nil {
		t.Fatal(err)
	}
	return eventlogdomain.Event{Kind: eventlogdomain.EventAccessRequested, ThreadID: show.ThreadID, RefID: req.RequestID, SessionID: asker.SessionID}, func() {
		if err := e.Permission.DecideRequest(ctx, owner, req.RequestID, permissiondomain.DecisionDenyMuteMachine); err != nil {
			t.Fatal(err)
		}
	}
}

func publishAsked(t *testing.T, e *testkit.Env, owner kernel.OwnerID, a library.Actor) (eventlogdomain.Event, func()) {
	id := publishRequest(t, e, a, owner)
	req, err := e.Store.Sharing().GetPublishRequest(ctx, owner, id)
	if err != nil {
		t.Fatal(err)
	}
	return eventlogdomain.Event{Kind: eventlogdomain.EventPublishRequested, ThreadID: req.ArtifactID, RefID: id, SessionID: a.SessionID}, func() {
		if _, err := e.Sharing.DecidePublish(ctx, owner, id, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0}); err != nil {
			t.Fatal(err)
		}
	}
}

func copyArrived(t *testing.T, e *testkit.Env, owner kernel.OwnerID, _ library.Actor) (eventlogdomain.Event, func()) {
	id := sharedWith(t, e, owner)
	return eventlogdomain.Event{Kind: eventlogdomain.EventCopyShared, RefID: id}, func() {
		if err := e.Store.Account().RemoveCopy(ctx, id, e.Clock.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

func copyBlocked(t *testing.T, e *testkit.Env, owner kernel.OwnerID, a library.Actor) (eventlogdomain.Event, func()) {
	ev, _ := copyArrived(t, e, owner, a)
	return ev, func() {
		c, err := e.Store.Sharing().GetCopy(ctx, ev.RefID)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Sharing.Block(ctx, owner, string(c.Owner), true); err != nil {
			t.Fatal(err)
		}
	}
}

func pageTakenDown(t *testing.T, e *testkit.Env, owner kernel.OwnerID, a library.Actor) (eventlogdomain.Event, func()) {
	e.Public(t)
	show, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)}})
	if err != nil {
		t.Fatal(err)
	}
	h, err := e.Sharing.PublishHere(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	page, err := e.Sharing.Publish(ctx, owner, show.ThreadID, sharing.PublishInput{HostID: h.ID})
	if err != nil {
		t.Fatal(err)
	}
	sent, err := e.Store.Sharing().GetSent(ctx, owner, page.ID)
	if err != nil {
		t.Fatal(err)
	}
	down := true
	e.Sharing.UseTakedowns(func(link string) bool { return down && strings.HasPrefix(link, page.Link) })
	return eventlogdomain.Event{Kind: eventlogdomain.EventCopyTakenDown, ThreadID: show.ThreadID, RefID: sent.RemoteID}, func() { down = false }
}

func mentionAsked(t *testing.T, e *testkit.Env, owner kernel.OwnerID, a library.Actor) (eventlogdomain.Event, func()) {
	e.Public(t)
	e.Handle(t, owner, "ana")
	bao, _ := e.Person(t, "bao")
	show, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", Summary: "@bao", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Sharing.ProcessMentions(ctx); err != nil {
		t.Fatal(err)
	}
	return eventlogdomain.Event{Kind: eventlogdomain.EventSharingChanged, ThreadID: show.ThreadID, RefID: "mention-ask:" + string(bao)}, func() {
		if err := e.Sharing.DecideMention(ctx, library.Caller{Account: owner}, show.ThreadID, string(bao), false); err != nil {
			t.Fatal(err)
		}
	}
}
