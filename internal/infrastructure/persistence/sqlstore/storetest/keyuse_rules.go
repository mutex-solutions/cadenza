package storetest

import (
	"context"
	"crypto/ed25519"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

func keyFromAskToEnd(w *keyWorld) {
	if got, err := w.pair(w.helper); err != nil || got != (keyuse.Warned{State: "pending", Warned: "no"}) {
		w.Fatalf("pair: %+v, %v", got, err)
	}
	_, err := w.tryAsk()
	w.refused("a computer nobody allowed asks", err, kernel.KindConflict, kernel.ReasonNotPaired)
	must(w.T, w.approve(1, false))
	id := w.ask()
	if got := w.stands(id, "waiting", "", false); got.Mine || got.Machine != w.agent.MachineID || got.Request == "" || got.Sig == "" {
		w.Errorf("a waiting request: %+v", got)
	}
	if got, err := w.svc.Request(w.ctx, keyuse.Person{Owner: owner}, id); err != nil || got.Mine {
		w.Errorf("nobody answered, and for a caller without a sign-in: mine %t, %v", got.Mine, err)
	}
	if got, err := w.check(id, 0, 0); err != nil || got != (keywire.State{State: "waiting"}) {
		w.Errorf("check while waiting: %+v, %v", got, err)
	}
	if state, err := w.answer(id); err != nil || state != "sent" {
		w.Fatalf("answer: %q, %v", state, err)
	}
	w.stands(id, "sent", "", false)
	keyFromAnswerToEnd(w, id)
}

func keyFromAnswerToEnd(w *keyWorld, id string) {
	_, err := w.answer(id)
	w.refused("a second answer", err, kernel.KindConflict, kernel.ReasonJustAnswered)
	if got, err := w.check(id, 0, 0); err != nil || got != (keywire.State{State: "live", Sealed: w.sealed}) {
		w.Errorf("the check that fetches the key: %s with %d letters, %v", got.State, len(got.Sealed), err)
	}
	if got, err := w.check(id, 0, 0); err != nil || got != (keywire.State{State: "live"}) {
		w.Errorf("the next check: %s with %d letters, %v; the key goes out once", got.State, len(got.Sealed), err)
	}
	if got, err := w.end(id, 3, 200, keywire.EndExit); err != nil || got != (keywire.State{State: "closed", Result: "exit"}) {
		w.Errorf("end: %+v, %v", got, err)
	}
	if got := w.stands(id, "closed", "exit", false); !got.Mine || got.Uses != 3 || got.Status != 200 {
		w.Errorf("the closed request: %+v", got)
	}
	other, err := w.svc.Request(w.ctx, keyuse.Person{Owner: owner, SignIn: "d_other"}, id)
	if err != nil || other.Mine {
		w.Errorf("for another sign-in: mine %t, %v", other.Mine, err)
	}
	_, err = w.answer(id)
	w.refused("an answer after the end", err, kernel.KindConflict, kernel.ReasonClosed)
}

func keyCounts(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestLive)
	counts := func(what string, uses, status int) {
		w.Helper()
		if got, err := w.svc.Request(w.ctx, w.person, id); err != nil || got.Uses != uses || got.Status != status {
			w.Errorf("%s: %d uses, last reply %d, %v; want %d and %d", what, got.Uses, got.Status, err, uses, status)
		}
	}
	for _, c := range []struct {
		what                         string
		uses, status, want, wantLast int
	}{
		{"a use under way", 1, 0, 1, 0},
		{"its reply", 1, 200, 1, 200},
		{"the check from before it", 1, 0, 1, 200},
		{"a new use", 2, 0, 2, 0},
		{"a check overtaken", 1, 404, 2, 0},
	} {
		_, err := w.check(id, c.uses, c.status)
		must(w.T, err)
		counts(c.what, c.want, c.wantLast)
	}
	_, err := w.end(id, 1, 200, keywire.EndExit)
	w.refused("an end with fewer uses", err, kernel.KindInvalid, "")
	w.stands(id, "live", "", false)
	_, err = w.check(id, 2, 200)
	must(w.T, err)
	_, err = w.end(id, 2, 0, keywire.EndEcho) // at the same count the end has the last word
	must(w.T, err)
	counts("the end", 2, 0)
	if got, err := w.end(id, 9, 500, keywire.EndExit); err != nil || got.Result != "echo" {
		w.Errorf("a second end: %+v, %v", got, err)
	}
	if got, err := w.check(id, 9, 500); err != nil || got.State != "closed" || got.Result != "echo" {
		w.Errorf("a check after the end: %+v, %v", got, err)
	}
	counts("after the end", 2, 0)
	w.pass(time.Hour)
	w.stands(id, "closed", "echo", false)
}

// A request that a helper may have used says so when its last report is
// missing, and only then.
func keyMissingReports(w *keyWorld) {
	w.allowed()
	for state, missing := range map[keydomain.RequestState]bool{keydomain.RequestSent: false, keydomain.RequestLive: true, keydomain.RequestStopping: true} {
		old := w.at(state)
		next := w.ask()
		w.stands(old, "closed", "replaced", missing)
		if _, err := w.end(old, 1, 200, keywire.EndExit); err != nil {
			w.Errorf("a late end: %v", err)
		}
		if got := w.stands(old, "closed", "replaced", missing); got.Uses != 0 {
			w.Errorf("a late end changed the count to %d", got.Uses)
		}
		_, err := w.answer(next)
		must(w.T, err)
		if _, err := w.end(next, 0, 0, keywire.EndLost); err != nil {
			w.Error(err)
		}
		w.stands(next, "closed", "lost", false)
	}
}

// Storage itself doesn't open a request again.
func keyOverIsOver(w *keyWorld) {
	id := w.allowed().ask()
	keys := w.store.Keys()
	before, err := keys.KeyRequest(w.ctx, owner, id)
	must(w.T, err)
	_, err = w.end(id, 0, 0, keywire.EndExit)
	must(w.T, err)
	if err := keys.SaveKeyRequest(w.ctx, before); err == nil {
		w.Error("a closed request was stored as waiting, without an error")
	}
	w.stands(id, "closed", "exit", false)
}

// unansweredWays are how a request can be over without anybody's answer.
func (w *keyWorld) unansweredWays() map[string]func(id string) {
	return map[string]func(id string){
		"refused": func(id string) { _, err := w.svc.Refuse(w.ctx, owner, id); must(w.T, err) },
		"stopped": func(id string) { _, err := w.svc.Stop(w.ctx, owner, id); must(w.T, err) },
		"ended":   func(id string) { _, err := w.end(id, 0, 0, keywire.EndExit); must(w.T, err) },
		"replaced": func(string) {
			_, err := w.tryAsk()
			w.refused("asking while a request waits", err, kernel.KindRateLimited, kernel.ReasonTooMany)
		},
	}
}

func keyWaits(w *keyWorld) {
	w.allowed()
	for what, end := range w.unansweredWays() {
		for i, wait := range []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 30 * time.Minute} {
			end(w.ask())
			told := len(w.push.all())
			for range 20 {
				_, err := w.tryAsk()
				w.refused(what, err, kernel.KindRateLimited, kernel.ReasonTooMany)
			}
			w.pass(wait - time.Millisecond)
			if _, err := w.tryAsk(); !kernel.HasReason(err, kernel.ReasonTooMany) {
				w.Errorf("%s %d times, %s later: %v", what, i+1, wait-time.Millisecond, err)
			}
			if got := len(w.push.all()); got != told {
				w.Errorf("%s: %d pushes while the computer waits", what, got-told)
			}
			w.pass(time.Millisecond)
		}
		// An answer ends the wait and the count.
		_, err := w.end(w.at(keydomain.RequestSent), 0, 0, keywire.EndExit)
		must(w.T, err)
	}

	// Nobody answered in time: the wait counts from the deadline, whoever looked when.
	_, err := w.end(w.ask(), 0, 0, keywire.EndExit)
	w.pass(time.Minute)
	must(w.T, err)
	w.ask()
	w.pass(10*time.Minute + 5*time.Minute - time.Millisecond)
	_, err = w.tryAsk()
	w.refused("asking after an expired request", err, kernel.KindRateLimited, kernel.ReasonTooMany)
	w.pass(time.Millisecond)

	// Neither pairing again nor a removal is a way around the wait.
	_, err = w.end(w.ask(), 0, 0, keywire.EndExit)
	must(w.T, err)
	_, err = w.pair(w.helper)
	must(w.T, err)
	_, err = w.tryAsk()
	w.refused("asking after pairing again", err, kernel.KindRateLimited, kernel.ReasonTooMany)
	w.remove()
	_, err = w.pair(w.helper)
	must(w.T, err)
	must(w.T, w.approve(2, false))
	_, err = w.tryAsk()
	w.refused("asking after a removal", err, kernel.KindRateLimited, kernel.ReasonTooMany)
}

// An agent can end its own session. A new one must not ask at once.
func keySessionEnded(w *keyWorld) {
	w.allowed()
	id := w.ask()
	_, err := w.store.Access().RevokeAgentSession(w.ctx, owner, w.agent.SessionID, w.clock.Now())
	must(w.T, err)
	w.newSession()
	_, err = w.tryAsk()
	w.refused("asking from the next session", err, kernel.KindRateLimited, kernel.ReasonTooMany)
	w.stands(id, "closed", "cancelled", false)
	w.pass(time.Minute)
	live := w.at(keydomain.RequestLive)
	must(w.T, w.store.Access().InTx(w.ctx, func(r accessRepo) error {
		return r.RemoveMachine(w.ctx, owner, w.agent.MachineID, w.clock.Now())
	}))
	w.stands(live, "stopping", "", false)
	// It can never ask again, so nobody is told that it is allowed.
	if got := w.helperRow(); got.Name != "vm" || got.State != "removed" {
		w.Errorf("a removed computer is called %q and is %s", got.Name, got.State)
	}
}

func keyAskedAgain(w *keyWorld) {
	w.allowed()
	id, request, sig := w.aRequest(nil)
	for range 2 {
		if got, err := w.svc.Ask(w.ctx, w.agent, request, sig); err != nil || got.State != "waiting" {
			w.Errorf("asked: %+v, %v", got, err)
		}
	}
	w.pass(3 * time.Minute)
	if got, err := w.svc.Ask(w.ctx, w.agent, request, sig); err != nil || got.State != "waiting" {
		w.Errorf("asked again later: %+v, %v", got, err)
	}
	if n := len(w.push.all()); n != 1 {
		w.Errorf("%d pushes, want 1", n)
	}
	_, other, otherSig := w.aRequest(func(r *keywire.Request) { r.ID = id })
	_, err := w.svc.Ask(w.ctx, w.agent, other, otherSig)
	w.refused("another request with the same id", err, kernel.KindConflict, "")
	w.stands(id, "waiting", "", false)
	_, err = w.svc.Refuse(w.ctx, owner, id)
	must(w.T, err)
	if got, err := w.svc.Ask(w.ctx, w.agent, request, sig); err != nil || got.State != "closed" {
		w.Errorf("asked again after the refusal: %+v, %v", got, err)
	}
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
		"an id of its own":   {func(r *keywire.Request) { r.ID = "kr_../answer" }, kernel.KindInvalid, ""},
		"another helper":     {func(r *keywire.Request) { r.Helper = "0011223344556677" }, kernel.KindForbidden, kernel.ReasonBadSignature},
		"a clock 121 s slow": {func(r *keywire.Request) { r.Asked -= 121; r.Deadline -= 121 }, kernel.KindConflict, kernel.ReasonStale},
		"a clock 121 s fast": {func(r *keywire.Request) { r.Asked += 121; r.Deadline += 121 }, kernel.KindConflict, kernel.ReasonStale},
		"12 hours ahead":     {func(r *keywire.Request) { r.Asked += 43200; r.Deadline += 43200 }, kernel.KindConflict, kernel.ReasonStale},
		"a deadline now":     {func(r *keywire.Request) { r.Asked -= 60; r.Deadline = r.Asked + 60 }, kernel.KindConflict, kernel.ReasonStale},
	} {
		_, request, sig := w.aRequest(c.change)
		_, err := w.svc.Ask(w.ctx, w.agent, request, sig)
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
	_, err = w.tryAsk()
	w.refused("a blocked computer", err, kernel.KindConflict, kernel.ReasonBlocked)
	w.remove()
	_, err = w.tryAsk()
	w.refused("a removed computer", err, kernel.KindConflict, kernel.ReasonNotPaired)
}

func keyDeadlines(w *keyWorld) {
	w.allowed()
	for state, want := range map[keydomain.RequestState][2]string{keydomain.RequestWaiting: {"closed", "expired"}, keydomain.RequestSent: {"closed", "expired"},
		keydomain.RequestLive: {"stopping", ""}, keydomain.RequestStopping: {"stopping", ""}} {
		id := w.at(state)
		w.pass(600*time.Second - time.Millisecond)
		w.stands(id, string(state), "", false)
		w.pass(time.Millisecond)
		if state == keydomain.RequestWaiting {
			_, err := w.answer(id)
			w.refused("an answer at the deadline", err, kernel.KindConflict, kernel.ReasonClosed)
		}
		if state == keydomain.RequestSent {
			if got, err := w.check(id, 0, 0); err != nil || got.Sealed != "" || got.State != "closed" {
				w.Errorf("a check at the deadline: %s with %d letters, %v", got.State, len(got.Sealed), err)
			}
		}
		w.stands(id, want[0], want[1], false)
		w.pass(time.Minute - time.Millisecond)
		w.stands(id, want[0], want[1], false)
		w.pass(time.Millisecond)
		if want[0] == "stopping" {
			w.stands(id, "closed", "unconfirmed", true)
		}
		w.pass(time.Hour)
	}
}

// movingLock lets time pass while a call waits for the lock.
type movingLock struct {
	keyuse.Store
	clock *kernel.FakeClock
	wait  time.Duration
}

type movingRepo struct {
	keyuse.Repo
	s *movingLock
}

func (s *movingLock) InTx(ctx context.Context, fn func(keyuse.Repo) error) error {
	return s.Store.InTx(ctx, func(r keyuse.Repo) error { return fn(movingRepo{r, s}) })
}

func (r movingRepo) LockRequests(ctx context.Context, o kernel.OwnerID, machineID string) error {
	err := r.Repo.LockRequests(ctx, o, machineID)
	r.s.clock.Advance(r.s.wait)
	return err
}

func keyTimeUnderLock(w *keyWorld) {
	id := w.allowed().ask()
	_, request, sig := w.aRequest(nil)
	slow := &movingLock{Store: w.store.Keys(), clock: w.clock, wait: 121 * time.Second}
	svc := keyuse.NewService(keyuse.Deps{Store: slow, Clock: w.clock, Server: keyServer})
	_, err := svc.Ask(w.ctx, w.agent, request, sig)
	w.refused("a request that was fresh before the wait", err, kernel.KindConflict, kernel.ReasonStale)
	slow.wait = 10 * time.Minute
	_, err = svc.Answer(w.ctx, w.person, id, keyuse.Answer{Sealed: w.sealed, SeenWarn: "no"})
	w.refused("an answer that waited past the deadline", err, kernel.KindConflict, kernel.ReasonClosed)
}

func keyOtherAccounts(w *keyWorld) {
	id := w.allowed().ask()
	chi := keyuse.Person{Owner: "o_chi", SignIn: w.person.SignIn}
	_, err := w.svc.Request(w.ctx, chi, id)
	w.refused("reading", err, kernel.KindNotFound, "")
	_, err = w.svc.Answer(w.ctx, chi, id, keyuse.Answer{Sealed: w.sealed, SeenWarn: "no"})
	w.refused("answering", err, kernel.KindNotFound, "")
	_, err = w.svc.Refuse(w.ctx, chi.Owner, id)
	w.refused("refusing", err, kernel.KindNotFound, "")
	_, err = w.svc.Stop(w.ctx, chi.Owner, id)
	w.refused("stopping", err, kernel.KindNotFound, "")
	_, err = w.svc.Approve(w.ctx, chi, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: 1, Warn: "no"})
	w.refused("approving", err, kernel.KindNotFound, "")
	_, err = w.svc.Block(w.ctx, chi.Owner, w.agent.MachineID, helperName(w.helper))
	w.refused("blocking", err, kernel.KindNotFound, "")
	_, err = w.svc.RemoveHelper(w.ctx, chi.Owner, w.agent.MachineID)
	w.refused("removing", err, kernel.KindNotFound, "")
	requests, err := w.svc.Requests(w.ctx, chi)
	must(w.T, err)
	helpers, err := w.svc.Helpers(w.ctx, chi.Owner)
	must(w.T, err)
	if len(requests)+len(helpers) != 0 {
		w.Errorf("another account sees %d requests and %d computers", len(requests), len(helpers))
	}
	w.stands(id, "waiting", "", false)
}

func keyStatements(w *keyWorld) {
	first := w.allowed().at(keydomain.RequestSent)
	other := ed25519.NewKeyFromSeed([]byte(strings.Repeat("b", ed25519.SeedSize)))
	check, sig := w.statement(keywire.OpCheck, first, 0, 0, "")
	end, endSig := w.statement(keywire.OpEnd, first, 0, 0, keywire.EndExit)
	foreign, foreignSig := w.statement(keywire.OpCheck, kernel.NewID("kr"), 0, 0, "")
	for what, c := range map[string][2]string{
		"another helper's":           {check, signKey(other, keywire.PrefixStatement, []byte(check))},
		"one for another request":    {foreign, foreignSig},
		"an end where a check goes":  {end, endSig},
		"one without a signature":    {check, ""},
		"one signed as another kind": {check, signKey(w.helper, keywire.PrefixRequest, []byte(check))},
	} {
		_, err := w.svc.Check(w.ctx, first, c[0], c[1])
		w.refused(what, err, kernel.KindForbidden, kernel.ReasonBadSignature)
		w.refused(what+", for the guard", w.svc.CheckSigned(w.ctx, keywire.OpCheck, first, c[0], c[1]), kernel.KindForbidden, kernel.ReasonBadSignature)
	}
	_, err := w.svc.End(w.ctx, first, check, sig)
	w.refused("a check where an end goes", err, kernel.KindForbidden, kernel.ReasonBadSignature)
	named := keywire.EncodeStatement(keywire.Statement{Op: keywire.OpCheck, ID: first, Helper: helperName(other), At: w.clock.Now().Unix()})
	_, err = w.svc.Check(w.ctx, first, string(named), signKey(w.helper, keywire.PrefixStatement, named))
	w.refused("one that names another helper", err, kernel.KindForbidden, kernel.ReasonBadSignature)

	w.pass(121 * time.Second)
	_, err = w.svc.Check(w.ctx, first, check, sig)
	w.refused("one 121 s old", err, kernel.KindConflict, kernel.ReasonStale)
	_, err = w.svc.End(w.ctx, first, end, endSig)
	w.refused("an end 121 s old", err, kernel.KindConflict, kernel.ReasonStale)
	w.stands(first, "sent", "", false)
	w.pass(-time.Second)
	for i, want := range []int{len(w.sealed), 0} { // the same statement twice
		if got, err := w.svc.Check(w.ctx, first, check, sig); err != nil || len(got.Sealed) != want {
			w.Errorf("statement sent %d times: %d sealed letters, %v; want %d", i+1, len(got.Sealed), err, want)
		}
	}
	for range 2 {
		if got, err := w.svc.End(w.ctx, first, end, endSig); err != nil || got.Result != "exit" {
			w.Errorf("the same end: %+v, %v", got, err)
		}
	}
	_, err = w.check(kernel.NewID("kr"), 0, 0)
	w.refused("one for a request nobody knows", err, kernel.KindNotFound, "")
}

// The list of an account has an end, but leaves out nothing that is open.
func keyManyRequests(w *keyWorld) {
	id := w.allowed().ask()
	must(w.T, w.store.Keys().InTx(w.ctx, func(r keyuse.Repo) error {
		q, err := r.KeyRequest(w.ctx, owner, id)
		if err != nil {
			return err
		}
		for i := range 600 {
			old := *q
			old.ID, old.AskedAt = kernel.NewID("kr"), q.AskedAt.Add(time.Duration(i+1)*time.Second)
			if err := r.AddKeyRequest(w.ctx, &old); err != nil {
				return err
			}
			old.State, old.Result, old.ClosedAt = keydomain.RequestClosed, "exit", old.AskedAt
			if err := r.SaveKeyRequest(w.ctx, &old); err != nil {
				return err
			}
		}
		return nil
	}))
	rows, err := w.svc.Requests(w.ctx, w.person)
	if err != nil || len(rows) != 501 || rows[500].ID != id {
		w.Errorf("%d requests, %v; want the 500 newest and the open one", len(rows), err)
	}
	w.pass(10 * time.Minute)
	rows, err = w.svc.Requests(w.ctx, w.person)
	if err != nil || slices.ContainsFunc(rows, func(r keyuse.RequestRow) bool { return r.State != "closed" }) {
		w.Errorf("the list shows a request as open after its deadline, %v", err)
	}
}

func keyPush(w *keyWorld) {
	w.allowed()
	_, err := w.svc.Approve(w.ctx, keyuse.Person{Owner: owner, SignIn: "d_tablet"}, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: 1, Warn: "no"})
	must(w.T, err)
	_, err = w.svc.Approve(w.ctx, keyuse.Person{Owner: owner}, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: 1, Warn: "no"})
	must(w.T, err) // the console has no sign-in
	must(w.T, w.approve(1, false))
	first := w.ask()
	_, err = w.answer(first)
	must(w.T, err)
	w.remove()
	_, err = w.pair(w.helper)
	must(w.T, err)
	_, err = w.svc.Approve(w.ctx, keyuse.Person{Owner: owner, SignIn: "d_new"}, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: 2, Warn: "no"})
	must(w.T, err)
	second := w.ask()
	if got, want := w.push.all(), []string{"o_1 " + first + " d_phone,d_tablet", "o_1 " + second + " d_new"}; !slices.Equal(got, want) {
		w.Errorf("told %q, want %q", got, want)
	}
}
