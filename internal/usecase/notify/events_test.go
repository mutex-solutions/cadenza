package notify_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestSettingsRoundTripAndDefaults(t *testing.T) {
	e, owner, _ := setup(t)
	got, err := e.Notify.Settings(ctx, owner)
	if err != nil || got != notifydomain.DefaultPreferences() {
		t.Fatalf("defaults before anything is saved: %+v %v", got, err)
	}
	in := notifydomain.DefaultPreferences()
	in.Question, in.Shows, in.PrivateTitles = false, notifydomain.ShowsWho, true
	in.Quiet = notifydomain.QuietHours{On: true, Start: "23:00", End: "06:30", TimeZone: "Europe/Berlin"}
	if _, err := e.Notify.SaveSettings(ctx, owner, in); err != nil {
		t.Fatal(err)
	}
	if got, _ = e.Notify.Settings(ctx, owner); got != in {
		t.Fatalf("saved %+v, read %+v", in, got)
	}
	in.Quiet.End = "23:00"
	if _, err := e.Notify.SaveSettings(ctx, owner, in); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("invalid quiet hours saved: %v", err)
	}
}

// hiding is nothing personal, or else everything.
func hiding(private bool) string {
	if private {
		return notifydomain.ShowsNothing
	}
	return notifydomain.ShowsEverything
}

func TestPrivateTitlesKeepAgentTextOffTheLockScreen(t *testing.T) {
	for _, private := range []bool{true, false} {
		e, owner, a := setup(t)
		set := notifydomain.DefaultPreferences()
		set.Shows, set.PrivateTitles = hiding(private), private
		if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
			t.Fatal(err)
		}
		sub := e.Bus.Subscribe(20)
		if _, err := e.Library.Ask(ctx, a, library.AskInput{Title: "Secret plan", Text: "q?", Notify: "launch codes?", RetryID: "q1"}); err != nil {
			t.Fatal(err)
		}
		drain(t, e, sub)
		sub.Close()
		m := e.Push.Messages()[0]
		if shown := strings.Contains(m.Title+m.Body, "launch codes"); shown == private {
			t.Fatalf("private titles %v: %+v", private, m)
		}
	}
}

// Each event that notifies does so exactly once, however often it is
// delivered (a reconnect or a replay hands the same events over again).
func TestEachEventNotifiesOnce(t *testing.T) {
	e, owner, a := setup(t)
	sub := e.Bus.Subscribe(20)
	if _, err := e.Library.Ask(ctx, a, library.AskInput{Title: "T", Text: "q?", RetryID: "q1"}); err != nil {
		t.Fatal(err)
	}
	var events []eventlogdomain.Event
	for len(sub.C) > 0 {
		events = append(events, <-sub.C)
	}
	sub.Close()
	if len(e.Push.Messages()) != 0 {
		t.Fatal("nothing is sent before the events are handled")
	}
	threadID := ""
	for _, ev := range events {
		if ev.ThreadID != "" {
			threadID = ev.ThreadID
		}
	}
	more := []struct {
		kind string
		want string
	}{
		{eventlogdomain.EventCopyShared, notifydomain.KindShared},
		{eventlogdomain.EventPublishRequested, notifydomain.KindRequest},
		{eventlogdomain.EventCopyPublished, notifydomain.KindPublish},
		{eventlogdomain.EventDeviceSignedIn, notifydomain.KindDevice},
	}
	refs := map[string]string{eventlogdomain.EventCopyShared: sharedWith(t, e, owner), eventlogdomain.EventPublishRequested: publishRequest(t, e, a, owner)}
	for i, m := range more {
		ev := eventlogdomain.Event{Seq: int64(1000 + i), Owner: owner, Kind: m.kind, ThreadID: threadID, RefID: refs[m.kind], At: e.Clock.Now()}
		if m.kind == eventlogdomain.EventCopyPublished {
			ev.RefID = linkBy(t, e, a, threadID, false)
		}
		events = append(events, ev)
	}
	for range 3 {
		for _, ev := range events {
			if err := e.Notify.Handle(ctx, ev); err != nil {
				t.Fatal(err)
			}
		}
	}
	kinds := map[string]int{}
	for _, m := range e.Push.Messages() {
		kinds[m.Kind]++
	}
	want := map[string]int{notifydomain.KindQuestion: 1, notifydomain.KindShared: 1,
		notifydomain.KindRequest: 1, notifydomain.KindPublish: 1, notifydomain.KindDevice: 1}
	for k, n := range want {
		if kinds[k] != n {
			t.Fatalf("kind %s: %d notifications, want %d (all: %v)", k, kinds[k], n, kinds)
		}
	}
}

// publishRequest is a request of a's to send work of its own to a person.
func publishRequest(t *testing.T, e *testkit.Env, a library.Actor, owner kernel.OwnerID) string {
	t.Helper()
	show, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Report", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Sharing.AddHost(ctx, owner, sharing.ShareHostInput{URL: "https://team.test", Key: sharingdomain.PrefixHostKey + "k"}); err != nil {
		t.Fatal(err)
	}
	out, err := e.Sharing.AgentShare(ctx, a, show.ThreadID, sharing.AgentShareInput{ToPerson: "mai@people.test"})
	if err != nil {
		t.Fatal(err)
	}
	return out.RequestID
}

func TestKindsTurnedOffDoNotNotify(t *testing.T) {
	e, owner, a := setup(t)
	set := notifydomain.DefaultPreferences()
	set.Question = false
	if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
		t.Fatal(err)
	}
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	if _, err := e.Library.Ask(ctx, a, library.AskInput{Title: "T", Text: "q?", RetryID: "q1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Library.Ask(ctx, a, library.AskInput{Title: "T", Text: "ok?", Review: true, RetryID: "q2"}); err != nil {
		t.Fatal(err)
	}
	drain(t, e, sub)
	for _, m := range e.Push.Messages() {
		if m.Kind == notifydomain.KindQuestion {
			t.Fatalf("questions are off: %+v", m)
		}
	}
}

func TestQuietHoursHoldThenSummarizeOnce(t *testing.T) {
	e, owner, a := setup(t)
	set := notifydomain.DefaultPreferences()
	set.Quiet = notifydomain.QuietHours{On: true, Start: "08:00", End: "10:00", TimeZone: "UTC"} // the clock starts at 09:00 UTC
	if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
		t.Fatal(err)
	}
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	for i, text := range []string{"one?", "two?"} {
		if _, err := e.Library.Ask(ctx, a, library.AskInput{Title: "T", Text: text, RetryID: "q" + string(rune('1'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	drain(t, e, sub)
	if err := e.Notify.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(e.Push.Messages()); n != 0 {
		t.Fatalf("quiet hours hold everything back, got %d", n)
	}
	e.Clock.Advance(time.Hour) // 10:00: quiet hours are over
	for range 2 {
		if err := e.Notify.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	msgs := e.Push.Messages()
	if len(msgs) != 1 || msgs[0].Kind != notifydomain.KindSummary || msgs[0].Body != "Claude Code asks a question, and 1 more." {
		t.Fatalf("one summary when quiet hours end: %+v", msgs)
	}
	log, _ := e.Notify.Log(ctx, owner)
	statuses := map[string]int{}
	for _, it := range log.Items {
		statuses[it.Status]++
	}
	if statuses[notifydomain.StatusHeld] != 0 || statuses[notifydomain.StatusSummarized] < 2 || statuses[notifydomain.StatusSent] != 1 {
		t.Fatalf("log %+v", statuses)
	}
}

// sharedWith has a contact send owner a copy, as another server would with
// a host key, and returns the copy's id.
func sharedWith(t *testing.T, e *testkit.Env, owner kernel.OwnerID) string {
	t.Helper()
	e.Handle(t, owner, "ana")
	bao, _ := e.Person(t, "bao")
	if err := e.Sharing.Always(ctx, owner, string(bao), true); err != nil {
		t.Fatal(err)
	}
	key, err := e.Sharing.AddHostKey(ctx, bao, "Home")
	if err != nil {
		t.Fatal(err)
	}
	k, err := e.Sharing.AuthenticateHostKey(ctx, key.Key)
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.Sharing.Receive(ctx, k, sharing.IncomingCopy{Audience: sharingdomain.AudiencePerson, To: "@ana",
		Content: sharing.CopyContent{Title: "Plan", Kind: "post", Version: 1}})
	if err != nil {
		t.Fatal(err)
	}
	return out.ID
}

// linkBy records a public link that agent a made of an artifact.
func linkBy(t *testing.T, e *testkit.Env, a library.Actor, artifact string, synced bool) string {
	t.Helper()
	c := sharingdomain.NewSent(sharingdomain.Original{Owner: a.Owner, ArtifactID: artifact, Title: "Plan", Version: 1},
		sharingdomain.AudiencePublic, synced, e.Clock.Now())
	c.SentBy, c.MachineID = "Codex", a.MachineID
	if err := e.Store.Sharing().CreateSent(ctx, c); err != nil {
		t.Fatal(err)
	}
	return c.ID
}

// A link's notification names the agent that made it, not the one that made
// the artifact, and says when the link keeps up to date. Nothing personal names
// neither.
func TestLinkNotificationNamesItsMaker(t *testing.T) {
	for _, c := range []struct {
		private bool
		want    [2][2]string // title and body: a frozen link, then one that keeps up to date
	}{
		{false, [2][2]string{{"Codex made a public page on macbook", "Plan"},
			{"Codex made a public page on macbook", "Plan. It keeps up to date."}}},
		{true, [2][2]string{{"An agent made a public page", "Open Cadenza to see it."},
			{"An agent made a public page that keeps up to date", "Open Cadenza to see it."}}},
	} {
		e, owner, a := setup(t)
		show, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)}})
		if err != nil {
			t.Fatal(err)
		}
		set := notifydomain.DefaultPreferences()
		set.Shows, set.PrivateTitles = hiding(c.private), c.private
		if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
			t.Fatal(err)
		}
		_, other := e.Session(t, e.Machine(t, "macbook"), "s2")
		for i, synced := range []bool{false, true} {
			ev := eventlogdomain.Event{Seq: int64(2000 + i), Owner: owner, Kind: eventlogdomain.EventCopyPublished, ThreadID: show.ThreadID,
				RefID: linkBy(t, e, other, show.ThreadID, synced), At: e.Clock.Now()}
			if err := e.Notify.Handle(ctx, ev); err != nil {
				t.Fatal(err)
			}
		}
		msgs := e.Push.Messages()
		if len(msgs) != 2 {
			t.Fatalf("messages %+v", msgs)
		}
		for i, want := range c.want {
			if m := msgs[i]; m.Title != want[0] || m.Body != want[1] {
				t.Errorf("private %v: message %+v, want %q", c.private, m, want)
			}
		}
	}
}

// A standalone ask posts its decision and asks: one notification, as the
// question, so its switch alone decides whether anything arrives. Needs you
// counts the question either way.
func TestAnAskNotifiesOnceAsItsQuestion(t *testing.T) {
	for _, on := range []bool{true, false} {
		e, owner, a := setup(t)
		set := notifydomain.DefaultPreferences()
		set.Question = on
		if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
			t.Fatal(err)
		}
		sub := e.Bus.Subscribe(20)
		if _, err := e.Library.Ask(ctx, a, library.AskInput{Text: "Rename the billing table?", Why: "the name clashes",
			IfYes: "I rename it", IfNo: "I keep it", RequireContext: true, RetryID: "q1"}); err != nil {
			t.Fatal(err)
		}
		drain(t, e, sub)
		sub.Close()
		msgs := e.Push.Messages()
		if !on && len(msgs) != 0 {
			t.Fatalf("questions are off, yet the ask sent %+v", msgs)
		}
		if on && (len(msgs) != 1 || msgs[0].Kind != notifydomain.KindQuestion) {
			t.Fatalf("an ask must notify once, as a question: %+v", msgs)
		}
		if n, err := e.Library.NeedsYou(ctx, owner); err != nil || n != 1 {
			t.Fatalf("questions on=%v: Needs you counts %d (%v), want the one question", on, n, err)
		}
	}
}

// A post whose template asks a question buzzes once. Alone it is the
// question; with work beside it, it still notifies as work when questions
// are off.
func TestAPostThatAsksNotifiesOnce(t *testing.T) {
	options := library.AttachmentInput{Template: "options",
		Data: []byte(`{"question":"Which layout?","options":[{"title":"One","text":"a"},{"title":"Two","text":"b"}]}`)}
	for _, c := range []struct {
		name     string
		question bool
		work     bool
		want     []string
	}{
		{"only a question", true, false, []string{notifydomain.KindQuestion}},
		{"only a question, questions off", false, false, nil},
		{"work and a question", true, true, []string{notifydomain.KindQuestion}},
		{"work and a question, questions off", false, true, []string{notifydomain.KindReview}},
	} {
		e, owner, a := setup(t)
		set := notifydomain.DefaultPreferences()
		set.Question = c.question
		if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
			t.Fatal(err)
		}
		atts := []library.AttachmentInput{options}
		if c.work {
			atts = append(atts, file(t, e, a))
		}
		sub := e.Bus.Subscribe(20)
		if _, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Layout", RetryID: "r1", Attachments: atts}); err != nil {
			t.Fatal(err)
		}
		drain(t, e, sub)
		sub.Close()
		var got []string
		for _, m := range e.Push.Messages() {
			got = append(got, m.Kind)
		}
		if !slices.Equal(got, c.want) {
			t.Fatalf("%s: sent %v, want %v", c.name, got, c.want)
		}
	}
}

// A message that names somebody or something says so, so the relay gets its
// text; with nothing personal it never does.
func TestTitledFollowsWhatShows(t *testing.T) {
	for _, private := range []bool{true, false} {
		e, owner, a := setup(t)
		set := notifydomain.DefaultPreferences()
		set.Shows, set.PrivateTitles = hiding(private), private
		if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
			t.Fatal(err)
		}
		sub := e.Bus.Subscribe(20)
		if _, err := e.Library.Ask(ctx, a, library.AskInput{Title: "T", Text: "q?", Notify: "rename it?", RetryID: "q1"}); err != nil {
			t.Fatal(err)
		}
		drain(t, e, sub)
		sub.Close()
		if m := e.Push.Messages()[0]; m.Titled == private {
			t.Fatalf("private titles %v: titled %v", private, m.Titled)
		}
	}
	e, owner, _ := setup(t)
	if _, err := e.Notify.Test(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if e.Push.Messages()[0].Titled {
		t.Fatal("a test notification carries no text to show")
	}
}

// A push badges the app icon with this source's count plus what the phone
// said needs the owner on its other sources.
func TestBadgeAddsThePhonesOtherSources(t *testing.T) {
	e, owner, a := setup(t)
	list, _ := e.Notify.Devices(ctx, owner)
	id := list.Devices[0].ID
	if err := e.Notify.SetBadgeOthers(ctx, owner, id, 5); err != nil {
		t.Fatal(err)
	}
	if err := e.Notify.SetBadgeOthers(ctx, owner, id, -1); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("negative count: %v", err)
	}
	if err := e.Notify.SetBadgeOthers(ctx, owner, "d_none", 1); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("unknown device: %v", err)
	}
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	if _, err := e.Library.Ask(ctx, a, library.AskInput{Title: "T", Text: "q?", RetryID: "q1"}); err != nil {
		t.Fatal(err)
	}
	drain(t, e, sub)
	if m := e.Push.Messages()[0]; m.Badge != 6 {
		t.Fatalf("badge %d, want 1 here + 5 elsewhere", m.Badge)
	}
	if err := e.Notify.Remove(ctx, owner, id); err != nil {
		t.Fatal(err)
	}
	if err := e.Notify.SetBadgeOthers(ctx, owner, id, 2); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a removed device takes no badge: %v", err)
	}
}

// A phone registering again (a relay handle is new each time) keeps what it
// said of its other sources, so the badge stays the total in between.
func TestBadgeOfOtherSourcesOutlivesANewRegistration(t *testing.T) {
	e, owner, _ := setup(t)
	first, err := e.Notify.Register(ctx, owner, "si_phone", notify.DeviceInput{Provider: "webpush", Token: json.RawMessage(`{"endpoint":"https://push.test/a"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Notify.SetBadgeOthers(ctx, owner, first.DeviceID, 5); err != nil {
		t.Fatal(err)
	}
	second, err := e.Notify.Register(ctx, owner, "si_phone", notify.DeviceInput{Provider: "webpush", Token: json.RawMessage(`{"endpoint":"https://push.test/b"}`)})
	if err != nil {
		t.Fatal(err)
	}
	ds, err := e.Store.Notify().ListActiveDevices(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if want := map[bool]int{true: 5}[d.ID == second.DeviceID]; d.BadgeOthers != want {
			t.Fatalf("device %s (new %v) adds %d, want %d", d.ID, d.ID == second.DeviceID, d.BadgeOthers, want)
		}
	}
}
