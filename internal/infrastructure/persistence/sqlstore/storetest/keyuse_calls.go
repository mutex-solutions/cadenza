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
	id := w.allowed().ask(nil)
	_, request, sig := w.aRequest(named("OTHER"))
	slow := &movingLock{Store: w.store.Keys(), clock: w.clock, wait: 121 * time.Second}
	svc := keyuse.NewService(keyuse.Deps{Store: slow, Clock: w.clock, Server: keyServer})
	_, err := svc.Ask(w.ctx, w.agent, request, sig)
	w.refused("a request that was fresh before the wait", err, kernel.KindConflict, kernel.ReasonStale)
	_, err = svc.Answer(w.ctx, w.person, id, keyuse.Answer{Sealed: w.sealed})
	w.refused("an answer that waited too long", err, kernel.KindConflict, kernel.ReasonClosed)
}

func keyOtherAccounts(w *keyWorld) {
	id := w.allowed().ask(nil)
	chi := keyuse.Person{Owner: "o_chi", SignIn: w.person.SignIn}
	_, err := w.svc.Request(w.ctx, chi, id)
	w.refused("reading", err, kernel.KindNotFound, "")
	_, err = w.svc.Answer(w.ctx, chi, id, keyuse.Answer{Sealed: w.sealed})
	w.refused("answering", err, kernel.KindNotFound, "")
	_, err = w.svc.Refuse(w.ctx, chi.Owner, id)
	w.refused("refusing", err, kernel.KindNotFound, "")
	_, err = w.svc.Stop(w.ctx, chi.Owner, id)
	w.refused("stopping", err, kernel.KindNotFound, "")
	_, err = w.svc.Approve(w.ctx, chi, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: 1})
	w.refused("approving", err, kernel.KindNotFound, "")
	theirs := keyuse.Computer{Owner: chi.Owner, MachineID: w.agent.MachineID}
	_, err = w.svc.Block(w.ctx, theirs, w.looked())
	w.refused("blocking", err, kernel.KindNotFound, "")
	_, err = w.svc.NoMatch(w.ctx, theirs, w.looked())
	w.refused("other words", err, kernel.KindNotFound, "")
	_, err = w.svc.RemoveHelper(w.ctx, theirs)
	w.refused("removing", err, kernel.KindNotFound, "")
	requests, err := w.svc.Requests(w.ctx, chi)
	must(w.T, err)
	helpers, err := w.svc.Helpers(w.ctx, chi.Owner)
	must(w.T, err)
	if len(requests)+len(helpers) != 0 {
		w.Errorf("another account sees %d requests and %d computers", len(requests), len(helpers))
	}
	w.stands(id, "waiting", "")
}

func keyStatements(w *keyWorld) {
	first := w.allowed().at(keydomain.RequestSent, keywire.Hour)
	other := ed25519.NewKeyFromSeed([]byte(strings.Repeat("b", ed25519.SeedSize)))
	check, sig := w.say(first, keywire.Statement{Op: keywire.OpCheck})
	end, endSig := w.say(first, keywire.Statement{Op: keywire.OpEnd, Reason: keywire.EndCancel})
	foreign, foreignSig := w.say(kernel.NewID("kr"), keywire.Statement{Op: keywire.OpCheck})
	for what, c := range map[string][2]string{
		"another identity's":         {check, signKey(other, keywire.PrefixStatement, []byte(check))},
		"one for another request":    {foreign, foreignSig},
		"an end where a check goes":  {end, endSig},
		"one without a signature":    {check, ""},
		"one signed as another kind": {check, signKey(w.helper, keywire.PrefixRequest, []byte(check))},
	} {
		_, err := w.svc.Check(w.ctx, first, c[0], c[1])
		w.refused(what, err, kernel.KindForbidden, kernel.ReasonBadSignature)
		w.refused(what+", for the guard", w.svc.CheckSigned(w.ctx, keywire.OpCheck, first, c[0], c[1]), kernel.KindForbidden, kernel.ReasonBadSignature)
	}
	for what, call := range map[string]func() (keywire.State, error){
		"end": func() (keywire.State, error) { return w.svc.End(w.ctx, first, check, sig) }, "start": func() (keywire.State, error) { return w.svc.Start(w.ctx, first, check, sig) },
		"report": func() (keywire.State, error) { return w.svc.Report(w.ctx, first, check, sig) }} {
		_, err := call()
		w.refused("a check where this goes: "+what, err, kernel.KindForbidden, kernel.ReasonBadSignature)
	}
	named := keywire.EncodeStatement(keywire.Statement{Op: keywire.OpCheck, ID: first, Helper: helperName(other), At: w.clock.Now().Unix()})
	_, err := w.svc.Check(w.ctx, first, string(named), signKey(w.helper, keywire.PrefixStatement, named))
	w.refused("one that names another identity", err, kernel.KindForbidden, kernel.ReasonBadSignature)
	for i, want := range []int{len(w.sealed), 0} { // the same statement twice
		if got, err := w.svc.Check(w.ctx, first, check, sig); err != nil || len(got.Sealed) != want {
			w.Errorf("statement sent %d times: %d sealed letters, %v; want %d", i+1, len(got.Sealed), err, want)
		}
	}
	w.pass(121 * time.Second)
	_, err = w.svc.Check(w.ctx, first, check, sig)
	w.refused("one 121 s old", err, kernel.KindConflict, kernel.ReasonStale)
	_, err = w.svc.End(w.ctx, first, end, endSig)
	w.refused("an end 121 s old", err, kernel.KindConflict, kernel.ReasonStale)
	w.stands(first, "live", "")
	_, err = w.check(kernel.NewID("kr"))
	w.refused("one for a request nobody knows", err, kernel.KindForbidden, kernel.ReasonBadSignature)
}

// addHistory stores n requests that were over long ago, like q.
func (w *keyWorld) addHistory(id string, n int, change func(q *keydomain.Request)) {
	w.Helper()
	must(w.T, w.store.Keys().InTx(w.ctx, func(r keyuse.Repo) error {
		q, err := r.KeyRequest(w.ctx, owner, id)
		if err != nil {
			return err
		}
		for i := range n {
			old := *q
			old.Name, old.State = "HISTORY", keydomain.RequestWaiting // TOKEN is reserved by the open request.
			old.ID, old.AskedAt = kernel.NewID("kr"), q.AskedAt.Add(time.Duration(i+1)*time.Second)
			if change != nil {
				change(&old)
			}
			if err := r.AddKeyRequest(w.ctx, &old); err != nil {
				return err
			}
			old.State, old.Result, old.ClosedAt = keydomain.RequestClosed, keywire.Refused, old.AskedAt
			if err := r.SaveKeyRequest(w.ctx, &old); err != nil {
				return err
			}
		}
		return nil
	}))
}

// The list of an account has an end, but leaves out nothing that is open, and
// starts with what waits.
func keyManyRequests(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestLive, keywire.Hour)
	w.addHistory(id, 250, nil)
	w.newSession()
	waits := w.ask(nil)
	rows, err := w.svc.Requests(w.ctx, w.person)
	if err != nil || len(rows) != 202 || rows[0].ID != waits || rows[201].ID != id && rows[200].ID != id {
		w.Fatalf("%d requests, %v; want the waiting one, the 200 newest and the open one", len(rows), err)
	}
	if !slices.IsSortedFunc(rows[1:], func(a, b keyuse.RequestRow) int { return b.Asked.Compare(a.Asked) }) {
		w.Error("the others aren't the newest first")
	}
	w.pass(2 * time.Hour)
	rows, err = w.svc.Requests(w.ctx, w.person)
	if err != nil || len(rows) != 200 || slices.ContainsFunc(rows, func(r keyuse.RequestRow) bool { return r.State != "closed" }) {
		w.Errorf("%d requests, %v, or one shown as open after its time", len(rows), err)
	}
}

// countingStore counts the transactions, each of which takes a lock.
type countingStore struct {
	keyuse.Store
	n int
}

func (s *countingStore) InTx(ctx context.Context, fn func(keyuse.Repo) error) error {
	s.n++
	return s.Store.InTx(ctx, fn)
}

// An agent that reads how its requests stand takes the computer's lock only
// where one of them has to be closed, and sees the same either way.
func keyGrantsWithoutLock(w *keyWorld) {
	store := &countingStore{Store: w.store.Keys()}
	svc := keyuse.NewService(keyuse.Deps{Store: store, Clock: w.clock, Server: keyServer})
	reads := func(what string, locks int, states ...string) {
		w.Helper()
		store.n = 0
		grants, err := svc.Grants(w.ctx, w.agent)
		got := []string{}
		for _, g := range grants {
			got = append(got, g.State+g.Result)
		}
		if err != nil || store.n != locks || !slices.Equal(got, states) {
			w.Errorf("%s: %q after %d locks, %v; want %q after %d", what, got, store.n, err, states, locks)
		}
	}
	reads("nothing was ever asked", 0)
	id := w.allowed().at(keydomain.RequestLive, keywire.QuarterHour)
	reads("a key in use", 0, "live")
	w.pass(15 * time.Minute)
	reads("its time is over", 1, "closedover")
	reads("and that is stored", 0, "closedover")
	w.stands(id, "closed", "over")
	w.ask(named("OTHER"))
	_, err := w.block()
	must(w.T, err)
	reads("after the owner blocked the computer", 0, "closedended", "closedover")
}

// Many long commands end the list early instead of filling the server's memory.
func keyLongList(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestLive, keywire.Hour)
	w.addHistory(id, 40, func(q *keydomain.Request) { q.Body = strings.Repeat("a", 50<<10) })
	rows, err := w.svc.Requests(w.ctx, w.person)
	size := 0
	for _, r := range rows {
		size += len(r.Request)
	}
	if err != nil || len(rows) != 21 || size > 1<<20+16<<10 || rows[20].ID != id {
		w.Errorf("%d requests with %d letters, %v", len(rows), size, err)
	}
}

// A command that runs with a key given once has its Stop in the list, however
// many requests came after it, and however long those are.
func keyRunningStaysListed(w *keyWorld) {
	w.allowed()
	for what, x := range map[string]struct {
		newer int
		body  string
	}{"many newer ones": {newer: 250}, "long newer ones": {newer: 40, body: strings.Repeat("a", 50<<10)}} {
		id := w.at(keydomain.RequestLive, keywire.Once)
		w.started(id, aStart(keywire.Automatic, 1))
		w.addHistory(id, x.newer, func(q *keydomain.Request) {
			q.Name = "TOKEN"
			if x.body != "" {
				q.Body = x.body
			}
		})
		listed := func(when string, want bool) {
			w.Helper()
			rows, err := w.svc.Requests(w.ctx, w.person)
			at := slices.IndexFunc(rows, func(r keyuse.RequestRow) bool { return r.ID == id })
			if err != nil || (at >= 0) != want {
				w.Errorf("%s, %s: at %d of %d, %v", what, when, at, len(rows), err)
			} else if want && (len(rows[at].Runs) != 1 || rows[at].Runs[0].Result != keywire.Running || rows[at].Result != keywire.Consumed) {
				w.Errorf("%s, %s: %+v", what, when, rows[at])
			}
			if !slices.IsSortedFunc(rows, func(a, b keyuse.RequestRow) int { return b.Asked.Compare(a.Asked) }) {
				w.Errorf("%s, %s: not the newest first", what, when)
			}
		}
		must(w.T, w.report(id, 1, keywire.Running, 0))
		listed("while it runs", true)
		w.pass(2 * time.Minute)
		listed("after its computer fell silent", false)
		must(w.T, w.report(id, 1, keywire.Running, 0))
		listed("heard of again", true)
		must(w.T, w.report(id, 1, keywire.Worked, 0))
		listed("once it ended", false)
		w.pass(time.Hour)
		w.newSession()
	}
}

func keyPush(w *keyWorld) {
	w.signIn("d_tablet", "")
	w.signIn("d_new", "")
	w.allowed()
	_, err := w.svc.Approve(w.ctx, keyuse.Person{Owner: owner, SignIn: "d_tablet"}, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: 1})
	must(w.T, err)
	_, err = w.svc.Approve(w.ctx, keyuse.Person{Owner: owner}, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: 1})
	must(w.T, err) // the console has no sign-in
	must(w.T, w.approve(1, false))
	first := w.ask(nil)
	_, err = w.answer(first, 0)
	must(w.T, err)
	w.remove()
	w.fresh()
	_, err = w.pair(w.helper)
	must(w.T, err)
	_, err = w.svc.Approve(w.ctx, keyuse.Person{Owner: owner, SignIn: "d_new"}, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: 2})
	must(w.T, err)
	second := w.ask(nil)
	if got, want := w.push.all(), []string{"o_1 " + first + " d_phone,d_tablet", "o_1 " + second + " d_new"}; !slices.Equal(got, want) {
		w.Errorf("told %q, want %q", got, want)
	}
}
