package notify_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// showing sets what owner's notifications show.
func showing(t *testing.T, e *testkit.Env, owner kernel.OwnerID, shows string) {
	t.Helper()
	_, err := e.Notify.ChangeSettings(ctx, owner, notifydomain.PreferencesChange{Shows: &shows})
	noErr(t, err)
}

// The question itself shows, without Markdown signs and with secrets hidden
// whichever client sent it, and the delivery log keeps none of it.
func TestAQuestionShowsItselfAndIsNotLogged(t *testing.T) {
	const secret = "ghp" + "_0123456789abcdefghijABCDEFGHIJ012345"
	for shows, want := range map[string][2]string{
		notifydomain.ShowsNothing:    {"An agent asks a question", "Open Cadenza to see it."},
		notifydomain.ShowsWho:        {"Claude Code asks a question", "On “vm-03”."},
		notifydomain.ShowsEverything: {"Claude Code asks on “vm-03”", "Keep the promo field with [redacted"},
	} {
		e, owner, a := setup(t)
		showing(t, e, owner, shows)
		sub := e.Bus.Subscribe(20)
		_, err := e.Library.Ask(ctx, a, library.AskInput{Title: "Checkout", Text: "Keep the **promo**\nfield with `" + secret + "`?", RetryID: "q1"})
		noErr(t, err)
		drain(t, e, sub)
		sub.Close()
		m := e.Push.Messages()[0]
		if m.Title != want[0] || !strings.HasPrefix(m.Body, want[1]) || strings.Contains(m.Body, secret[:12]) {
			t.Errorf("showing %s: %q, %q", shows, m.Title, m.Body)
		}
		log, err := e.Notify.Log(ctx, owner)
		noErr(t, err)
		if raw, _ := json.Marshal(log); strings.Contains(string(raw), "promo") {
			t.Errorf("showing %s, the delivery log keeps the question: %s", shows, raw)
		}
	}
}

// Of several questions the first still open shows.
func TestTheFirstOpenQuestionShows(t *testing.T) {
	e, owner, a := setup(t)
	showing(t, e, owner, notifydomain.ShowsEverything)
	sub := e.Bus.Subscribe(50)
	defer sub.Close()
	out, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)},
		Questions: []library.PostQuestion{{Text: "One?"}, {Text: "Two?"}, {Text: "Three?"}}})
	noErr(t, err)
	qs, err := e.Store.Library().ListQuestions(ctx, owner, out.ThreadID)
	noErr(t, err)
	for _, q := range qs {
		if q.Text == "One?" {
			_, err := e.Library.Answer(ctx, owner, q.ID, library.AnswerInput{Text: "yes"})
			noErr(t, err)
		}
	}
	drain(t, e, sub)
	if msgs := e.Push.Messages(); len(msgs) != 1 || msgs[0].Title != "Claude Code asks 2 questions on “vm-03”" || msgs[0].Body != "Two? · Plan" {
		t.Fatalf("%+v", msgs)
	}
}

// The summary after quiet hours says the latest of what waited as the owner
// chose, and only a number when no names may show then.
func TestTheSummarySaysWhatTheOwnerChose(t *testing.T) {
	for shows, want := range map[string]string{
		notifydomain.ShowsNothing:    "2 notifications are waiting in Cadenza.",
		notifydomain.ShowsWho:        "2 notifications are waiting in Cadenza.", // they were held back while everything showed
		notifydomain.ShowsEverything: "Claude Code asks on “vm-03”, and 1 more.",
	} {
		e, owner, a := setup(t)
		set := notifydomain.DefaultPreferences()
		set.Shows, set.PrivateTitles = notifydomain.ShowsEverything, false
		set.Quiet = notifydomain.QuietHours{On: true, Start: "08:00", End: "12:00", TimeZone: "UTC"} // it is 9:00
		_, err := e.Notify.SaveSettings(ctx, owner, set)
		noErr(t, err)
		sub := e.Bus.Subscribe(50)
		for _, title := range []string{"First", "Second"} {
			_, err := e.Library.Ask(ctx, a, library.AskInput{Title: title, NewThread: true, Text: "Is " + title + " right?", RetryID: title})
			noErr(t, err)
			drain(t, e, sub)
			e.Clock.Advance(time.Minute)
		}
		sub.Close()
		showing(t, e, owner, shows)
		e.Clock.Advance(4 * time.Hour)
		noErr(t, e.Notify.Tick(ctx))
		msgs := e.Push.Messages()
		if len(msgs) != 1 || msgs[0].Body != want || msgs[0].Titled != (shows == notifydomain.ShowsEverything) {
			t.Errorf("showing %s: %+v, want %q", shows, msgs, want)
		}
	}
}

// An older server saved private titles on with any other setting, so on is
// nobody's choice: they get who and where like somebody new. Off was chosen and
// stays, and so does what a newer server saved. An old app that saves all
// settings at once keeps a choice it can't name.
func TestAnUpgradeKeepsAChoiceAndGivesTheDefaultToTheRest(t *testing.T) {
	e, owner, _ := setup(t)
	for raw, want := range map[string]string{
		`{"question":true,"private_titles":false,"quiet":{"start":"22:00","end":"07:00"}}`:  notifydomain.ShowsEverything,
		`{"question":true,"private_titles":true,"quiet":{"start":"22:00","end":"07:00"}}`:   notifydomain.ShowsWho,
		`{"question":false,"quiet":{"on":true,"start":"22:00","end":"07:00"}}`:              notifydomain.ShowsWho,
		`{"private_titles":true,"shows":"nothing","quiet":{"start":"22:00","end":"07:00"}}`: notifydomain.ShowsNothing,
		`{"private_titles":true,"shows":"later","quiet":{"start":"22:00","end":"07:00"}}`:   notifydomain.ShowsNothing,
	} {
		noErr(t, e.Store.Notify().SaveNotifySettings(ctx, owner, json.RawMessage(raw), e.Clock.Now()))
		if got, err := e.Notify.Settings(ctx, owner); err != nil || got.Shows != want {
			t.Errorf("%s shows %q (%v), want %q", raw, got.Shows, err, want)
		}
	}
	showing(t, e, owner, notifydomain.ShowsWho)
	old := notifydomain.DefaultPreferences()
	old.Shows, old.Publish = "", false
	if got, err := e.Notify.SaveSettings(ctx, owner, old); err != nil || got.Shows != notifydomain.ShowsWho || got.Publish {
		t.Errorf("an old app changed another switch: %+v %v", got, err)
	}
}

// Somebody who never chose hears who and where of an artifact only they can
// open or that is hidden, and none of its words, nor does the delivery log.
func TestWithoutAChoiceNoWordOfAnArtifactLeaves(t *testing.T) {
	for name, may := range map[string]permission.ArtifactAccessInput{
		"only its owner": {Rule: permissiondomain.RuleOwnerOnly}, "hidden": {Rule: permissiondomain.RuleOwnerOnly, Hidden: true}} {
		e, owner, a := setup(t)
		sub := e.Bus.Subscribe(50)
		out, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Merger", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)}})
		noErr(t, err)
		noErr(t, e.Permission.SetArtifactAccess(ctx, owner, out.ThreadID, may))
		_, err = e.Library.Ask(ctx, a, library.AskInput{ThreadID: out.ThreadID, Text: "Sell Acme?", Notify: "sell acme", RetryID: "q1"})
		noErr(t, err)
		drain(t, e, sub)
		sub.Close()
		msgs := e.Push.Messages()
		if len(msgs) != 2 || msgs[1].Title != "Claude Code asks a question" || msgs[1].Body != "On “vm-03”." {
			t.Fatalf("%s: %+v", name, msgs)
		}
		log, err := e.Notify.Log(ctx, owner)
		noErr(t, err)
		sent, _ := json.Marshal([]any{msgs, log})
		if low := strings.ToLower(string(sent)); strings.Contains(low, "merger") || strings.Contains(low, "acme") {
			t.Errorf("%s: %s", name, sent)
		}
	}
}

// free is how an agent and a person who write words into their names appear.
const free = "Free words"

// Held back or sent at once, a notification that shows who and where has no
// word an agent chose as its name, also when everything showed at first.
func TestAnAgentsOwnNameStaysOutOfWhoAndWhere(t *testing.T) {
	for name, c := range map[string]struct {
		held, then, want string
	}{
		"held as who and where": {notifydomain.ShowsWho, notifydomain.ShowsWho, "An agent asks a question."},
		"held as everything":    {notifydomain.ShowsEverything, notifydomain.ShowsWho, "1 notification is waiting in Cadenza."},
		"everything":            {notifydomain.ShowsEverything, notifydomain.ShowsEverything, "free words asks on “vm-03”."},
	} {
		e, owner, a := setup(t)
		key, err := e.Access.MintSessionKey(ctx, &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: owner, MachineID: a.MachineID},
			access.SessionKeyInput{Agent: free, AgentSessionID: "own-name"})
		noErr(t, err)
		as, err := e.Access.Authenticate(ctx, key.SessionKey)
		noErr(t, err)
		a.SessionID, a.Agent = as.SessionID, as.Agent
		set := notifydomain.DefaultPreferences()
		set.Shows, set.PrivateTitles = c.held, c.held != notifydomain.ShowsEverything
		set.Quiet = notifydomain.QuietHours{On: true, Start: "08:00", End: "12:00", TimeZone: "UTC"} // it is 9:00
		_, err = e.Notify.SaveSettings(ctx, owner, set)
		noErr(t, err)
		sub := e.Bus.Subscribe(50)
		_, err = e.Library.Ask(ctx, a, library.AskInput{Title: "T", NewThread: true, Text: "q?", RetryID: "q1"})
		noErr(t, err)
		drain(t, e, sub)
		sub.Close()
		showing(t, e, owner, c.then)
		e.Clock.Advance(4 * time.Hour)
		noErr(t, e.Notify.Tick(ctx))
		if msgs := e.Push.Messages(); len(msgs) != 1 || msgs[0].Body != c.want {
			t.Errorf("%s: %+v, want %q", name, msgs, c.want)
		}
	}
}
