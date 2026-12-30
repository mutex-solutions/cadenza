package storetest

import (
	"crypto/ed25519"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// A session has one open request for each name. Asking for it again says which
// one, and ends nothing.
func keyBusy(w *keyWorld) {
	w.allowed()
	for _, state := range []keydomain.RequestState{keydomain.RequestWaiting, keydomain.RequestSent, keydomain.RequestLive} {
		id := w.at(state, keywire.Hour)
		for _, change := range []func(*keywire.Request){nil, once, aPage} {
			if _, got, err := w.tryAsk(change); err != nil || got != (keyuse.KeyState{State: "busy", ID: id}) {
				w.Errorf("asking while one is %s: %+v, %v", state, got, err)
			}
		}
		if got := w.stands(id, string(state), ""); got.ID != id {
			w.Errorf("the open one changed: %+v", got)
		}
		w.newSession()
	}
	if n := len(w.push.all()); n != 1 {
		w.Errorf("%d pushes, want 1: the first request still waits for the same", n)
	}
	w.ask(nil)
	w.ask(named("token")) // another name: the case counts
	w.ask(named("OTHER"))
	if rows, err := w.svc.Requests(w.ctx, w.person); err != nil || len(rows) != 6 {
		w.Errorf("%d requests, %v", len(rows), err)
	}
}

// A session sees its own requests: what is open, and else how the last one of
// each name ended.
func keyGrants(w *keyWorld) {
	w.allowed()
	grants := func(want ...keywire.Grant) {
		w.Helper()
		if got, err := w.svc.Grants(w.ctx, w.agent); err != nil || got == nil || !slices.Equal(got, want) {
			w.Errorf("grants %+v, %v, want %+v", got, err, want)
		}
	}
	grants()
	first := w.at(keydomain.RequestLive, keywire.QuarterHour)
	open := keywire.Grant{ID: first, Name: "TOKEN", Method: "env", Until: t0.Add(15 * time.Minute).Unix(), State: "live"}
	grants(open)
	w.pass(time.Second)
	page := w.ask(func(r *keywire.Request) { aPage(r); r.Name = "studio" })
	_, err := w.svc.Refuse(w.ctx, owner, page)
	must(w.T, err)
	refused := keywire.Grant{ID: page, Name: "studio", Method: "fill", Site: "https://studio.test", State: "closed", Result: "refused"}
	grants(refused, open)
	_, err = w.svc.Stop(w.ctx, owner, first)
	must(w.T, err)
	open.State, open.Result = "closed", "stopped"
	grants(refused, open)
	w.pass(time.Minute)
	second := w.ask(nil)
	grants(keywire.Grant{ID: second, Name: "TOKEN", Method: "env", State: "waiting"}, refused)
	w.pass(30 * time.Second) // nobody asked how it stands
	grants(keywire.Grant{ID: second, Name: "TOKEN", Method: "env", State: "closed", Result: "ended"}, refused)
	w.newSession()
	grants()
}

// Storage itself doesn't open a request again.
func keyOverIsOver(w *keyWorld) {
	id := w.allowed().ask(nil)
	keys := w.store.Keys()
	before, err := keys.KeyRequest(w.ctx, owner, id)
	must(w.T, err)
	for range 2 {
		if got, err := w.end(id); err != nil || got.State != "closed" || got.Result != "ended" {
			w.Errorf("end: %+v, %v", got, err)
		}
	}
	if err := keys.SaveKeyRequest(w.ctx, before); err == nil {
		w.Error("a closed request was stored as waiting, without an error")
	}
	w.stands(id, "closed", "ended")
}

// Refused or unanswered, a session waits longer each time, and only that
// session. A key ends the wait and the count.
func keyWaits(w *keyWorld) {
	w.allowed()
	other := *w
	for what, end := range map[string]func(id string){
		"refused": func(id string) { _, err := w.svc.Refuse(w.ctx, owner, id); must(w.T, err) },
		"stopped": func(id string) { _, err := w.svc.Stop(w.ctx, owner, id); must(w.T, err) },
	} {
		for i, wait := range []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 30 * time.Minute} {
			end(w.ask(nil))
			told := len(w.push.all())
			for _, name := range []string{"TOKEN", "OTHER"} {
				_, _, err := w.tryAsk(named(name))
				w.refused(what, err, kernel.KindRateLimited, kernel.ReasonTooMany)
			}
			w.pass(wait - time.Millisecond)
			if _, _, err := w.tryAsk(nil); !kernel.HasReason(err, kernel.ReasonTooMany) {
				w.Errorf("%s %d times, %s later: %v", what, i+1, wait-time.Millisecond, err)
			}
			if got := len(w.push.all()); got != told {
				w.Errorf("%s: %d pushes while the session waits", what, got-told)
			}
			w.pass(time.Millisecond)
		}
		_, err := w.end(w.at(keydomain.RequestSent, 0))
		must(w.T, err)
		w.pass(time.Second)
	}
	// Taking a request back costs less, but not nothing.
	for _, wait := range []time.Duration{0, time.Minute, 5 * time.Minute} {
		_, err := w.end(w.ask(nil))
		must(w.T, err)
		if wait > 0 {
			_, _, err := w.tryAsk(nil)
			w.refused("taken back again", err, kernel.KindRateLimited, kernel.ReasonTooMany)
		}
		w.pass(wait)
	}
	w.pass(keydomain.CountedFor) // the computer's own count is over
	_, err := w.svc.Refuse(w.ctx, owner, w.ask(nil))
	must(w.T, err)
	other.newSession()
	other.ask(nil) // of the same computer, and didn't hear a no
}

// A computer's sessions share the wait after requests in a row that got no
// key: a new one doesn't begin anew. A key ends it for all of them.
func keyComputerWaits(w *keyWorld) {
	w.allowed()
	no := func() {
		w.Helper()
		_, err := w.svc.Refuse(w.ctx, owner, w.ask(nil))
		must(w.T, err)
		w.newSession()
	}
	no()
	for _, wait := range []time.Duration{0, time.Minute, 5 * time.Minute, 30 * time.Minute, 30 * time.Minute} {
		no()
		if wait > 0 {
			_, _, err := w.tryAsk(nil)
			w.refused("a new session", err, kernel.KindRateLimited, kernel.ReasonTooMany)
			w.pass(wait - time.Millisecond)
			if _, _, err := w.tryAsk(nil); !kernel.HasReason(err, kernel.ReasonTooMany) {
				w.Errorf("a new session %s later: %v", wait-time.Millisecond, err)
			}
			w.pass(time.Millisecond)
		}
	}
	w.at(keydomain.RequestLive, keywire.Hour)
	w.newSession()
	w.pass(time.Second)
	no()
	no()
	w.ask(nil)
}

// Ten requests of one computer may wait, from however many sessions, and
// phones hear once of those for the same.
func keyTenOfAComputer(w *keyWorld) {
	w.allowed()
	first := w.ask(named("ONE"))
	for _, names := range [][]string{{"TWO", "THREE"}, {"ONE", "TWO", "FOUR"}, {"ONE", "TWO", "THREE", "FOUR"}} {
		w.newSession()
		for _, name := range names {
			w.ask(named(name))
		}
	}
	if n := len(w.push.all()); n != 4 {
		w.Errorf("%d pushes for four names", n)
	}
	w.newSession()
	_, _, err := w.tryAsk(named("FIVE"))
	w.refused("an eleventh of the computer", err, kernel.KindRateLimited, kernel.ReasonTooMany)
	_, err = w.answer(first, keywire.QuarterHour)
	must(w.T, err)
	_, _, err = w.tryAsk(named("MORE"))
	w.refused("answered", err, kernel.KindRateLimited, kernel.ReasonTooMany)
	_, err = w.svc.Stop(w.ctx, owner, first)
	must(w.T, err)
	w.ask(func(r *keywire.Request) { aPage(r); r.Name = "FIVE" })
	if n := len(w.push.all()); n != 5 {
		w.Errorf("%d pushes, want one more for a page", n)
	}
}

// A request that nobody asks about any more ends after thirty seconds, one
// that is asked about after ten minutes.
func keyNobodyPolls(w *keyWorld) {
	w.allowed()
	id := w.ask(nil)
	w.pass(30*time.Second - time.Millisecond)
	w.stands(id, "waiting", "") // looking at it is no poll
	_, err := w.check(id)
	must(w.T, err)
	w.pass(30*time.Second - time.Millisecond)
	w.stands(id, "waiting", "")
	w.pass(time.Millisecond)
	_, err = w.answer(id, 0)
	w.refused("an answer nobody waits for", err, kernel.KindConflict, kernel.ReasonClosed)
	if got := w.stands(id, "closed", "ended"); !got.Closed.Equal(t0.Add(60*time.Second - time.Millisecond)) {
		w.Errorf("closed at %s", got.Closed)
	}
	id = w.ask(nil)
	for range 29 {
		w.pass(20 * time.Second)
		if got, err := w.check(id); err != nil || got.State != "waiting" {
			w.Fatalf("a poll: %+v, %v", got, err)
		}
	}
	w.pass(20 * time.Second)
	if got, err := w.check(id); err != nil || got.State != "closed" || got.Result != "expired" {
		w.Errorf("ten minutes later: %+v, %v", got, err)
	}
	w.pass(time.Hour)
	id = w.at(keydomain.RequestSent, keywire.Hour)
	w.pass(time.Minute)
	if got, err := w.check(id); err != nil || got.Sealed != "" || got.Result != "lost" {
		w.Errorf("fetched a minute later: %s %q with %d letters, %v", got.State, got.Result, len(got.Sealed), err)
	}
}

// An ended session takes its requests along, at once and with their sealed
// keys. Another one of the computer goes on.
func keySessionEnded(w *keyWorld) {
	w.allowed()
	first := *w
	ids := map[string]string{"stopped": w.at(keydomain.RequestSent, keywire.Hour), "ended": w.ask(named("OTHER"))}
	w.newSession()
	stays := w.at(keydomain.RequestLive, keywire.Hour)
	_, err := w.store.Access().RevokeAgentSession(w.ctx, owner, first.agent.SessionID, w.clock.Now())
	must(w.T, err)
	for want, id := range ids {
		if q, err := w.store.Keys().KeyRequest(w.ctx, owner, id); err != nil || q.State != keydomain.RequestClosed || q.Result != want || q.Sealed != "" {
			w.Errorf("as stored: %s %q, %v, want %s", q.State, q.Result, err, want)
		}
	}
	w.started(stays, aStart(keywire.Run, 1))
	w.stands(stays, "live", "")
}

func keyAskedAgain(w *keyWorld) {
	w.allowed()
	id, request, sig := w.aRequest(nil)
	again := func(want string) {
		w.Helper()
		if got, err := w.svc.Ask(w.ctx, w.agent, request, sig); err != nil || got != (keyuse.KeyState{State: want}) {
			w.Errorf("asked: %+v, %v, want %s", got, err, want)
		}
	}
	again("waiting")
	again("waiting")
	if n := len(w.push.all()); n != 1 {
		w.Errorf("%d pushes, want 1", n)
	}
	_, other, otherSig := w.aRequest(func(r *keywire.Request) { r.ID = id })
	_, err := w.svc.Ask(w.ctx, w.agent, other, otherSig)
	w.refused("another request with the same id", err, kernel.KindConflict, "")
	w.stands(id, "waiting", "")
	_, err = w.svc.Refuse(w.ctx, owner, id)
	must(w.T, err)
	w.pass(3 * time.Minute)
	again("closed")
}

func keyAskRefused(w *keyWorld) {
	w.allowed()
	for what, c := range map[string]struct {
		change func(*keywire.Request)
		kind   kernel.Kind
		reason string
	}{
		"another server":     {func(r *keywire.Request) { r.Server = "https://other.test" }, kernel.KindInvalid, ""},
		"another account":    {func(r *keywire.Request) { r.Account = "o_2" }, kernel.KindInvalid, ""},
		"another computer":   {func(r *keywire.Request) { r.Machine = kernel.NewID("m") }, kernel.KindInvalid, ""},
		"another session":    {func(r *keywire.Request) { r.Session = kernel.NewID("s") }, kernel.KindInvalid, ""},
		"another agent":      {func(r *keywire.Request) { r.Agent = "Your bank" }, kernel.KindInvalid, ""},
		"an id of its own":   {func(r *keywire.Request) { r.ID = "kr_../answer" }, kernel.KindInvalid, ""},
		"another identity":   {func(r *keywire.Request) { r.Helper = "0011223344556677" }, kernel.KindForbidden, kernel.ReasonBadSignature},
		"a clock 121 s slow": {func(r *keywire.Request) { r.Asked -= 121; r.Deadline -= 121 }, kernel.KindConflict, kernel.ReasonStale},
		"a clock 121 s fast": {func(r *keywire.Request) { r.Asked += 121; r.Deadline += 121 }, kernel.KindConflict, kernel.ReasonStale},
		"12 hours ahead":     {func(r *keywire.Request) { r.Asked += 43200; r.Deadline += 43200 }, kernel.KindConflict, kernel.ReasonStale},
		"a deadline now":     {func(r *keywire.Request) { r.Asked -= 60; r.Deadline = r.Asked + 60 }, kernel.KindConflict, kernel.ReasonStale},
	} {
		_, _, err := w.tryAsk(c.change)
		w.refused(what, err, c.kind, c.reason)
	}
	_, request, sig := w.aRequest(nil)
	agents := ed25519.NewKeyFromSeed([]byte(strings.Repeat("c", ed25519.SeedSize)))
	for what, s := range map[string]string{"the agent's own key": signKey(agents, keywire.PrefixRequest, []byte(request)),
		"another kind of message": signKey(w.helper, keywire.PrefixStatement, []byte(request)), "nothing": ""} {
		_, err := w.svc.Ask(w.ctx, w.agent, request, s)
		w.refused("signed with "+what, err, kernel.KindForbidden, kernel.ReasonBadSignature)
	}
	if rows, err := w.svc.Requests(w.ctx, w.person); err != nil || len(rows) != 0 {
		w.Errorf("%d requests stored, %v", len(rows), err)
	}
	if n := len(w.push.all()); n != 0 {
		w.Errorf("%d pushes", n)
	}
	_, err := w.svc.Ask(w.ctx, w.agent, request, sig)
	must(w.T, err)
	_, err = w.block()
	must(w.T, err)
	_, _, err = w.tryAsk(nil)
	w.refused("a blocked computer", err, kernel.KindConflict, kernel.ReasonBlocked)
	w.remove()
	_, _, err = w.tryAsk(nil)
	w.refused("a removed computer", err, kernel.KindConflict, kernel.ReasonNotPaired)
	w.fresh()
	_, _, err = w.tryAsk(nil)
	w.refused("one that paired with nobody", err, kernel.KindConflict, kernel.ReasonNotPaired)
	if _, err := w.pair(w.helper); err != nil {
		w.Fatal(err)
	}
	_, _, err = w.tryAsk(nil)
	w.refused("one nobody allowed yet", err, kernel.KindConflict, kernel.ReasonNotPaired)
}

// Five requests of one session may wait, each for another name. A sixth hears
// how long until the first of them runs out.
func keyFiveNames(w *keyWorld) {
	w.allowed()
	ids := []string{w.ask(named("ONE"))}
	w.pass(10 * time.Second)
	for _, name := range []string{"TWO", "THREE", "FOUR", "FIVE"} {
		ids = append(ids, w.ask(named(name)))
	}
	_, _, err := w.tryAsk(named("SIX"))
	w.refused("a sixth name", err, kernel.KindRateLimited, kernel.ReasonTooMany)
	var e *kernel.Error
	if !errors.As(err, &e) || e.RetryAfter != 590*time.Second {
		w.Errorf("the wait: %v", err)
	}
	if _, got, err := w.tryAsk(named("TWO")); err != nil || got.State != "busy" || got.ID != ids[1] {
		w.Errorf("a name that waits already: %+v, %v", got, err)
	}
	here := w.agent
	w.newSession()
	w.ask(named("SIX")) // another session has five of its own
	w.agent = here
	_, err = w.answer(ids[2], keywire.QuarterHour) // no longer waiting
	must(w.T, err)
	_, _, err = w.tryAsk(named("MORE"))
	w.refused("answered", err, kernel.KindRateLimited, kernel.ReasonTooMany)
	_, err = w.svc.Stop(w.ctx, owner, ids[2])
	must(w.T, err)
	w.ask(named("SIX"))
}
