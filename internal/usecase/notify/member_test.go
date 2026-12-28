package notify_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// team is an artifact of ana's that mai is on, mai's phone, and everything
// that happens after that.
type team struct {
	*testkit.Env
	ana, mai kernel.OwnerID
	agent    library.Actor
	plan     string
	sub      *eventlog.Subscription
	n        int
}

func setupTeam(t *testing.T, role string) *team {
	t.Helper()
	w := &team{Env: testkit.New(t)}
	w.ana, _ = w.Public(t)
	w.Handle(t, w.ana, "ana")
	w.mai, _ = w.Person(t, "mai")
	_, w.agent = w.Session(t, w.Machine(t, "vm-03"), "s1")
	w.plan = w.post(t, "", "Plan")
	w.place(t, role, librarydomain.ShareIn, w.Clock.Now())
	w.phone(t, w.mai, "1")
	set := notifydomain.DefaultPreferences()
	set.PrivateTitles = false
	w.settings(t, set)
	w.sub = w.Bus.SubscribeTo(w.mai, 100)
	t.Cleanup(w.sub.Close)
	w.Clock.Advance(time.Hour)
	return w
}

func (w *team) phone(t *testing.T, who kernel.OwnerID, id string) {
	t.Helper()
	_, err := w.Notify.Register(ctx, who, "", notify.DeviceInput{Provider: "webpush", Token: json.RawMessage(`{"endpoint":"https://push.test/` + id + `"}`)})
	noErr(t, err)
}

func (w *team) settings(t *testing.T, set notifydomain.Preferences) {
	t.Helper()
	_, err := w.Notify.SaveSettings(ctx, w.mai, set)
	noErr(t, err)
}

func (w *team) place(t *testing.T, role, state string, at time.Time) {
	t.Helper()
	noErr(t, w.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: w.ana, ArtifactID: w.plan, Person: w.mai, Role: role, State: state,
		CameBy: sharing.CameByHandle, CreatedAt: testkit.Start, AcceptedAt: at}))
}

// post adds a version to a thread, "" for a new one, and returns the thread.
func (w *team) post(t *testing.T, thread, title string) string {
	t.Helper()
	w.n++
	out, err := w.Library.Show(ctx, w.agent, library.ShowInput{ThreadID: thread, Title: title, Summary: "x", RetryID: fmt.Sprint("r", w.n),
		Attachments: []library.AttachmentInput{file(t, w.Env, w.agent)}})
	noErr(t, err)
	return out.ThreadID
}

func (w *team) ask(t *testing.T) {
	t.Helper()
	w.n++
	_, err := w.Library.Ask(ctx, w.agent, library.AskInput{ThreadID: w.plan, Text: "Ship it?", Notify: "for ana's phone", RetryID: fmt.Sprint("q", w.n)})
	noErr(t, err)
}

// titles are the kind, title and body of everything mai's phone got, each checked:
// it opens the artifact, names no computer of ana's and nothing written for
// her phone, not the question itself, and with private titles nobody.
func (w *team) titles(t *testing.T, private bool) []string {
	t.Helper()
	var got []string
	for _, m := range w.Push.Messages() {
		got = append(got, m.Kind+": "+m.Title+": "+m.Body)
		says := func(words string) bool { return strings.Contains(m.Title+m.Body, words) }
		if m.URL != "/a/"+w.plan || m.ThreadID != w.plan || says("vm-03") || says("for ana's phone") || says("Ship it") {
			t.Errorf("%+v", m)
		}
		if private && (says("Plan") || says("Second") || says("ana") || says("Claude")) {
			t.Errorf("with private titles: %+v", m)
		}
	}
	return got
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Mai's phone rings for what she may see and can do: with Can edit also for a
// question. It names Ana and never her computer or what the agent wrote for
// Ana's phone.
func TestAnInvitedPersonIsNotified(t *testing.T) {
	for role, want := range map[string]string{
		librarydomain.RoleEdit: "review: Claude Code posted · shared by ana: Second | question: Claude Code asks · shared by ana: Plan",
		librarydomain.RoleView: "review: Claude Code posted · shared by ana: Second",
	} {
		for _, private := range []bool{false, true} {
			w := setupTeam(t, role)
			set := notifydomain.DefaultPreferences()
			set.Shows, set.PrivateTitles = hiding(private), private
			w.settings(t, set)
			w.post(t, w.plan, "Second")
			w.ask(t)
			drain(t, w.Env, w.sub)
			got := w.titles(t, private)
			if all := strings.Join(got, " | "); !private && all != want || private && len(got) != strings.Count(want, "|")+1 {
				t.Errorf("%s, private %v: %q, want %q", role, private, all, want)
			}
		}
	}
}

// Everything that closes the artifact to Mai also ends what still waits to
// ring: the event was written while she was in. (A suspended owner closes it
// too: storetest, OriginalReach.)
func TestADelayedPushAfterSheIsOutSendsNothing(t *testing.T) {
	for name, end := range map[string]func(*testing.T, *team){
		"removed": func(t *testing.T, w *team) {
			w.place(t, librarydomain.RoleEdit, librarydomain.ShareRemoved, w.Clock.Now())
		},
		"left": func(t *testing.T, w *team) {
			w.place(t, librarydomain.RoleEdit, librarydomain.ShareLeft, w.Clock.Now())
		},
		"blocked":    func(t *testing.T, w *team) { noErr(t, w.Sharing.Block(ctx, w.ana, string(w.mai), true)) },
		"she blocks": func(t *testing.T, w *team) { noErr(t, w.Sharing.Block(ctx, w.mai, string(w.ana), true)) },
		"her account is suspended": func(t *testing.T, w *team) {
			noErr(t, w.Accounts.Suspend(ctx, w.ana, w.mai, account.SuspendInput{Suspended: true}))
		},
		"deleted": func(t *testing.T, w *team) { noErr(t, w.Library.Delete(ctx, w.ana, w.plan)) },
		"taken down": func(t *testing.T, w *team) {
			_, err := w.Store.Sharing().TakeDownArtifact(ctx, w.ana, w.plan, w.Clock.Now())
			noErr(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := setupTeam(t, librarydomain.RoleEdit)
			w.post(t, w.plan, "Second")
			w.ask(t)
			if len(w.sub.C) < 2 {
				t.Fatal("she got no rows while she was in")
			}
			end(t, w)
			drain(t, w.Env, w.sub)
			if sent := w.Push.Messages(); len(sent) != 0 {
				t.Fatalf("her phone still rang: %+v", sent)
			}
			w.tryPost(t)
			for len(w.sub.C) > 0 {
				if e := <-w.sub.C; e.Kind != eventlogdomain.EventSharedChanged {
					t.Errorf("a change after she is out reached her: %+v", e)
				}
			}
		})
	}
}

// tryPost adds another version if the artifact is still there.
func (w *team) tryPost(t *testing.T) {
	t.Helper()
	w.n++
	_, err := w.Library.Show(ctx, w.agent, library.ShowInput{ThreadID: w.plan, Title: "Third", Summary: "x", RetryID: fmt.Sprint("r", w.n),
		Attachments: []library.AttachmentInput{file(t, w.Env, w.agent)}})
	if err != nil && !kernel.Is(err, kernel.KindNotFound) && !kernel.Is(err, kernel.KindForbidden) && !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatal(err)
	}
}

// Her second device is asked about again after the first took its time.
func TestSheIsRemovedBetweenTwoDevices(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleEdit)
	w.phone(t, w.mai, "2")
	removed := make(chan struct{})
	svc := notify.NewService(notify.Deps{Repo: w.Store.Notify(), Senders: []notify.Sender{&slowPush{Push: w.Push, then: func() {
		w.place(t, librarydomain.RoleEdit, librarydomain.ShareRemoved, w.Clock.Now())
		close(removed)
	}}}, Describe: &lateCheck{Describer: usecase.Describer(w.Library, w.Sharing), removed: removed}, Counter: w.Library, Clock: w.Clock, Log: slog.New(slog.DiscardHandler)})
	w.ask(t)
	for len(w.sub.C) > 0 {
		noErr(t, svc.Handle(ctx, <-w.sub.C))
	}
	if sent := w.Push.Messages(); len(sent) != 1 {
		t.Fatalf("%d devices got it, want only the first: %+v", len(sent), sent)
	}
}

// Hold the second access check until removal, even when both sends start together.
type lateCheck struct {
	notify.Describer
	started atomic.Bool
	removed <-chan struct{}
}

func (d *lateCheck) Opens(ctx context.Context, owner kernel.OwnerID, thread string) (bool, error) {
	if d.started.Swap(true) {
		<-d.removed
	}
	return d.Describer.Opens(ctx, owner, thread)
}

type slowPush struct {
	*testkit.Push
	then func()
}

func (p *slowPush) Send(ctx context.Context, token json.RawMessage, m notify.Message) (notify.Result, error) {
	defer p.then()
	return p.Push.Send(ctx, token, m)
}

// Her own switches and quiet hours hold, whatever Ana's are.
func TestAnInvitedPersonsOwnSettingsHold(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleEdit)
	set := notifydomain.DefaultPreferences()
	set.Question = false
	w.settings(t, set)
	w.ask(t)
	drain(t, w.Env, w.sub)
	if sent := w.Push.Messages(); len(sent) != 0 {
		t.Fatalf("questions are off for her: %+v", sent)
	}
	set.Question = true
	set.Quiet = notifydomain.QuietHours{On: true, Start: "08:00", End: "12:00", TimeZone: "UTC"} // it is 10:00
	w.settings(t, set)
	w.ask(t)
	drain(t, w.Env, w.sub)
	if sent := w.Push.Messages(); len(sent) != 0 {
		t.Fatalf("it is quiet for her: %+v", sent)
	}
	w.Clock.Advance(3 * time.Hour)
	noErr(t, w.Notify.Tick(ctx))
	if sent := w.Push.Messages(); len(sent) != 1 || sent[0].Kind != notifydomain.KindSummary {
		t.Fatalf("one summary when it ends: %+v", sent)
	}
}

// What quiet hours held back is not counted once she is out; what is about
// something else still is.
func TestTheSummaryForgetsWhatClosed(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleEdit)
	set := notifydomain.DefaultPreferences()
	set.Quiet = notifydomain.QuietHours{On: true, Start: "08:00", End: "12:00", TimeZone: "UTC"}
	w.settings(t, set)
	w.ask(t)
	drain(t, w.Env, w.sub)
	if held := logStatuses(t, w.Env, w.mai)[notifydomain.StatusHeld]; held != 1 {
		t.Fatalf("%d held, want 1", held)
	}
	w.place(t, librarydomain.RoleEdit, librarydomain.ShareRemoved, w.Clock.Now())
	w.Clock.Advance(3 * time.Hour)
	noErr(t, w.Notify.Tick(ctx))
	if sent := w.Push.Messages(); len(sent) != 0 {
		t.Fatalf("a summary of nothing she may see: %+v", sent)
	}
	if left := logStatuses(t, w.Env, w.mai); len(left) != 0 {
		t.Fatalf("its title is still in her log: %v", left)
	}
}

// Coming in rings once, on both sides; a new role or leaving rings for nobody.
func TestComingInNotifies(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleView)
	w.phone(t, w.ana, "ana")
	now := w.Clock.Now()
	toMai := eventlogdomain.Event{Seq: 901, Owner: w.mai, Kind: eventlogdomain.EventSharedChanged, ThreadID: w.plan, RefID: w.plan, At: now}
	toAna := eventlogdomain.Event{Seq: 902, Owner: w.ana, Kind: eventlogdomain.EventSharingChanged, ThreadID: w.plan, RefID: string(w.mai), At: now}
	both := func() []notify.Message {
		before := len(w.Push.Messages())
		toMai.Seq, toAna.Seq = toMai.Seq+2, toAna.Seq+2
		noErr(t, w.Notify.Handle(ctx, toMai))
		noErr(t, w.Notify.Handle(ctx, toAna))
		return w.Push.Messages()[before:]
	}
	if sent := both(); len(sent) != 0 {
		t.Fatalf("she came an hour ago, this is something else: %+v", sent)
	}
	w.place(t, librarydomain.RoleView, librarydomain.ShareIn, now)
	sent := both()
	if len(sent) != 2 || sent[0].Title != "ana shared something with you" || sent[0].Body != "Plan" || sent[1].Title != "@mai can now open something you shared" ||
		sent[0].URL != "/a/"+w.plan || sent[1].URL != "/a/"+w.plan {
		t.Fatalf("both hear of it: %+v", sent)
	}
	w.place(t, librarydomain.RoleView, librarydomain.ShareLeft, now)
	if sent := both(); len(sent) != 0 {
		t.Fatalf("she left before it rang: %+v", sent)
	}
}
