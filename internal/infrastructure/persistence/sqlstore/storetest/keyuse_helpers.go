package storetest

import (
	"crypto/ed25519"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// A computer pairs with its own key: no agent's session has to be there.
func keyPairing(w *keyWorld) {
	status := func(state, id string, round int) {
		w.Helper()
		if got, err := w.svc.Status(w.ctx, w.agent.Computer); err != nil || got != (keywire.Status{State: state, HelperID: id, Round: round}) {
			w.Errorf("status %+v, %v, want %s", got, err, state)
		}
	}
	_, err := w.store.Access().RevokeAgentSession(w.ctx, owner, w.agent.SessionID, w.clock.Now())
	must(w.T, err)
	me := helperName(w.helper)
	status("unpaired", "", 0)
	if got, err := w.pair(w.helper); err != nil || got.State != "new" {
		w.Fatalf("pair: %+v, %v", got, err)
	}
	status("new", me, 1)
	must(w.T, w.approve(1, false))
	status("allowed", me, 1)
	first := w.helperRow()
	w.pass(time.Minute)
	if got, err := w.pair(w.helper); err != nil || got.State != "allowed" {
		w.Errorf("the same identity again: %+v, %v", got, err)
	}
	if got := w.helperRow(); got.Statement == first.Statement || got.Round != 1 || got.HelperID != me || got.Name != "vm" {
		w.Errorf("after pairing again: %+v", got)
	}
	other := ed25519.NewKeyFromSeed([]byte(strings.Repeat("b", ed25519.SeedSize)))
	_, err = w.pair(other)
	w.refused("another identity", err, kernel.KindConflict, kernel.ReasonPaired)
	_, err = w.block()
	must(w.T, err)
	if got, err := w.pair(w.helper); err != nil || got.State != "blocked" {
		w.Errorf("a blocked computer pairs again: %+v, %v", got, err)
	}
	status("blocked", me, 2)
	_, err = w.pair(other)
	w.refused("another identity on a blocked computer", err, kernel.KindConflict, kernel.ReasonPaired)
}

// A removed identity never pairs or asks again, whatever pairs after it, and
// on no other computer of the account either.
func keyRemovedForGood(w *keyWorld) {
	first := w.allowed().helper
	w.remove()
	_, err := w.pair(first)
	w.refused("a removed identity", err, kernel.KindConflict, kernel.ReasonNotPaired)
	w.fresh()
	if got, err := w.pair(w.helper); err != nil || got.State != "new" {
		w.Fatalf("a fresh identity: %+v, %v", got, err)
	}
	if got := w.helperRow(); got.Round != 2 || got.HelperID != helperName(w.helper) {
		w.Errorf("after a removal and a new pairing: %+v", got)
	}
	second := w.helper
	must(w.T, w.approve(2, false))
	w.helper = first
	_, _, err = w.tryAsk(nil)
	w.refused("the identity from before asks, while another is allowed", err, kernel.KindForbidden, kernel.ReasonBadSignature)
	w.remove()
	for what, k := range map[string]ed25519.PrivateKey{"the first": first, "the second": second} {
		_, err = w.pair(k)
		w.refused(what+" removed identity", err, kernel.KindConflict, kernel.ReasonNotPaired)
	}
	w.fresh()
	w.allowed()
	elsewhere := *w
	elsewhere.agent.MachineID = kernel.NewID("m")
	liveSession(w.T, w.store, elsewhere.agent.MachineID, kernel.NewID("s"))
	_, err = elsewhere.pair(first)
	w.refused("a removed identity on another computer", err, kernel.KindConflict, kernel.ReasonNotPaired)
	if rows, err := w.svc.Helpers(w.ctx, owner); err != nil || len(rows) != 1 {
		w.Errorf("%d computers, %v; the removed identities are no computers", len(rows), err)
	}
}

func keyPairingRefused(w *keyWorld) {
	for what, change := range map[string]func(*keywire.Pair){
		"another server":        func(p *keywire.Pair) { p.Server = "https://other.test" },
		"another account":       func(p *keywire.Pair) { p.Account = "o_2" },
		"another computer":      func(p *keywire.Pair) { p.Machine = kernel.NewID("m") },
		"a name without an end": func(p *keywire.Pair) { p.User = strings.Repeat("u", 4096) },
	} {
		statement, sig := w.pairing(w.helper, change)
		_, err := w.svc.PairHelper(w.ctx, w.agent.Computer, statement, sig)
		w.refused(what, err, kernel.KindInvalid, "")
	}
	for seconds, fine := range map[int64]bool{-121: false, -120: true, 120: true, 121: false} {
		statement, sig := w.pairing(w.helper, func(p *keywire.Pair) { p.At += seconds })
		_, err := w.svc.PairHelper(w.ctx, w.agent.Computer, statement, sig)
		if fine && err != nil {
			w.Errorf("%d s off: %v", seconds, err)
		} else if !fine {
			w.refused("a clock too far off", err, kernel.KindConflict, kernel.ReasonStale)
		}
	}
	other := ed25519.NewKeyFromSeed([]byte(strings.Repeat("b", ed25519.SeedSize)))
	statement, _ := w.pairing(w.helper, nil)
	for what, sig := range map[string]string{"another key": signKey(other, keywire.PrefixPair, []byte(statement)),
		"another kind of message": signKey(w.helper, keywire.PrefixStatement, []byte(statement)), "nothing": "", "no Base64": "?"} {
		_, err := w.svc.PairHelper(w.ctx, w.agent.Computer, statement, sig)
		w.refused("signed with "+what, err, kernel.KindForbidden, kernel.ReasonBadSignature)
	}
}

func keyWithoutSession(w *keyWorld) {
	w.allowed()
	_, err := w.store.Access().RevokeAgentSession(w.ctx, owner, w.agent.SessionID, w.clock.Now())
	must(w.T, err)
	_, _, err = w.tryAsk(nil)
	w.refused("asking from a session that ended", err, kernel.KindUnauthorized, "")
}

// What a person decided on an earlier look never undoes a block or a removal.
func keyLateApprovals(w *keyWorld) {
	must(w.T, w.allowed().approve(1, false)) // again, on another device
	conflict := func(what string, round int, unblock bool, state string) {
		w.Helper()
		w.refused(what, w.approve(round, unblock), kernel.KindConflict, "")
		if got := w.helperRow(); got.State != state {
			w.Errorf("%s: the computer is %s, want %s", what, got.State, state)
		}
	}
	conflict("allowing again what is allowed", 1, true, "allowed")
	conflict("an approval without a round", 0, false, "allowed")
	seen := w.looked()
	for range 2 { // blocking twice is blocking once
		if got, err := w.svc.Block(w.ctx, w.agent.Computer, seen); err != nil || got.State != "blocked" {
			w.Fatalf("block: %+v, %v", got, err)
		}
	}
	conflict("a late approval after a block", 1, false, "blocked")
	conflict("an ordinary approval of a blocked computer", 2, false, "blocked")
	conflict("allowing again, of the round before", 1, true, "blocked")
	must(w.T, w.approve(2, true))
	_, err := w.svc.Block(w.ctx, w.agent.Computer, seen)
	w.refused("a block of the round before", err, kernel.KindConflict, "")
	_, err = w.block()
	must(w.T, err)
	conflict("allowing again, meant for the block before", 2, true, "blocked")
	w.remove()
	w.remove()
	conflict("a late approval after a removal", 3, true, "removed")
	conflict("an approval of a removed computer", 4, false, "removed")
	conflict("allowing a removed computer again", 4, true, "removed")
	_, err = w.block()
	w.refused("blocking a removed computer", err, kernel.KindConflict, "")
	w.fresh()
	_, err = w.pair(w.helper)
	must(w.T, err)
	conflict("a late approval after pairing again", 3, false, "new")
	_, err = w.block()
	w.refused("blocking a computer nobody allowed", err, kernel.KindConflict, "")
	must(w.T, w.approve(4, false))
	_, err = w.svc.Approve(w.ctx, w.person, w.agent.MachineID, keyuse.Approval{Helper: "0011223344556677", Round: 4})
	w.refused("approving another identity", err, kernel.KindConflict, "")
	_, err = w.svc.Block(w.ctx, w.agent.Computer, keyuse.Pairing{Helper: "0011223344556677", Round: 4})
	w.refused("blocking another identity", err, kernel.KindConflict, "")
}

// Words that differ stop a new or an allowed computer until somebody compares
// again.
func keyNoMatch(w *keyWorld) {
	_, err := w.pair(w.helper)
	must(w.T, err)
	for round := 1; round <= 2; round++ { // first while it is new, then while it is allowed
		id := ""
		if round == 2 {
			id = w.at(keydomain.RequestLive, keywire.QuarterHour)
		}
		if got, err := w.svc.NoMatch(w.ctx, w.agent.Computer, w.looked()); err != nil || got.State != "nomatch" {
			w.Fatalf("they don't match: %+v, %v", got, err)
		}
		_, _, err := w.tryAsk(nil)
		w.refused("asking after other words", err, kernel.KindConflict, kernel.ReasonBlocked)
		if got, err := w.pair(w.helper); err != nil || got.State != "nomatch" {
			w.Errorf("pairing again after other words: %+v, %v", got, err)
		}
		if round == 2 {
			w.stands(id, "closed", "stopped")
		}
		w.refused("an earlier look", w.approve(round, false), kernel.KindConflict, "")
		must(w.T, w.approve(round+1, false))
	}
}

// A computer that pairs again for another user shows other words. Whoever
// compared the old ones said nothing about these.
func keyOtherWords(w *keyWorld) {
	user := "lan"
	pair := func() string {
		w.Helper()
		statement, sig := w.pairing(w.helper, func(p *keywire.Pair) { p.User = user })
		got, err := w.svc.PairHelper(w.ctx, w.agent.Computer, statement, sig)
		must(w.T, err)
		return got.State
	}
	pair()
	seen := w.looked()
	user = "mai"
	if got := pair(); got != "new" || w.looked().Round != 2 {
		w.Fatalf("other words while it waits: %s, round %d", got, w.looked().Round)
	}
	w.refused("a yes to the first words", w.approve(seen.Round, false), kernel.KindConflict, "")
	must(w.T, w.approve(2, false))
	if got := pair(); got != "allowed" || w.looked().Round != 2 {
		w.Errorf("the same words again: %s, round %d", got, w.looked().Round)
	}
	id := w.at(keydomain.RequestLive, keywire.Hour)
	if got := w.stands(id, "live", ""); got.User != "mai" || got.Gone {
		w.Errorf("the request's computer is for %q, gone %t", got.User, got.Gone)
	}
	user = "lan"
	if got := pair(); got != "new" {
		w.Errorf("other words of an allowed computer: %s", got)
	}
	w.stored(id, keydomain.RequestClosed, "stopped")
	_, _, err := w.tryAsk(nil)
	w.refused("asking before the new words were compared", err, kernel.KindConflict, kernel.ReasonNotPaired)
	w.refused("the yes of the round before", w.approve(2, false), kernel.KindConflict, "")
	must(w.T, w.approve(3, false))
	if h, err := w.store.Keys().KeyHelper(w.ctx, owner, w.agent.MachineID); err != nil || len(h.ApprovedBy) != 1 {
		w.Errorf("told of its requests: %+v, %v", h, err)
	}
	_, err = w.block()
	must(w.T, err)
	user = "mai"
	if got := pair(); got != "blocked" || w.looked().Round != 5 {
		w.Errorf("other words of a blocked computer: %s, round %d", got, w.looked().Round)
	}
	w.remove()
	if got := w.stands(id, "closed", "stopped"); !got.Gone {
		w.Error("nothing says that the computer has no identity any more")
	}
}

// keyUsedStops: the one program of a key given once hears of Stop, Block,
// Remove and the end of its session, as one of a key for a time does.
func keyUsedStops(w *keyWorld) {
	w.allowed()
	runs := func() string {
		w.Helper()
		id := w.ask(once)
		_, err := w.answer(id, 0)
		must(w.T, err)
		_, err = w.check(id)
		must(w.T, err)
		w.started(id, aStart(keywire.Automatic, 1))
		must(w.T, w.report(id, 1, keywire.Running, 0))
		if got, err := w.check(id); err != nil || got.Result != "consumed" {
			w.Errorf("while it runs: %+v, %v", got, err)
		}
		return id
	}
	hears := func(end, id string) {
		w.Helper()
		if got, err := w.check(id); err != nil || got.State != "closed" || got.Result != "stopped" {
			w.Errorf("after %s: %+v, %v", end, got, err)
		}
		must(w.T, w.reported(id, keywire.Statement{Attempt: 1, Result: keywire.Failed, Status: 137, Reason: keywire.Stopped}))
		w.pass(time.Hour)
	}
	id := runs()
	_, err := w.svc.Stop(w.ctx, owner, id)
	must(w.T, err)
	if row := w.stands(id, "closed", "stopped"); row.Counts.Confirmed != 1 || row.Runs[0].Result != keywire.Running {
		w.Errorf("stopped while it runs: %+v", row)
	}
	hears("Stop", id)
	if row := w.stands(id, "closed", "stopped"); row.Runs[0].Reason != keywire.Stopped || row.Runs[0].Code != 137 {
		w.Errorf("how it ended: %+v", row.Runs)
	}
	_, err = w.svc.Stop(w.ctx, owner, id)
	w.refused("stopping what is over", err, kernel.KindConflict, kernel.ReasonClosed)
	id = runs()
	must(w.T, w.reported(id, keywire.Statement{Attempt: 1, Result: keywire.Failed, Status: 137, Reason: "unheard"}))
	if row := w.stands(id, "closed", "consumed"); row.Runs[0].Result != keywire.Failed || row.Runs[0].Reason != "unheard" {
		w.Errorf("ended because its server was away: %+v", row.Runs)
	}
	w.pass(time.Hour)
	id = runs()
	must(w.T, w.report(id, 1, keywire.Worked, 0))
	_, err = w.svc.Stop(w.ctx, owner, id)
	w.refused("stopping what ended by itself", err, kernel.KindConflict, kernel.ReasonClosed)
	w.stands(id, "closed", "consumed")
	w.pass(time.Hour)
	id = runs()
	_, err = w.block()
	must(w.T, err)
	hears("Block", id)
	must(w.T, w.approve(w.looked().Round, true))
	id = runs()
	_, err = w.store.Access().RevokeAgentSession(w.ctx, owner, w.agent.SessionID, w.clock.Now())
	must(w.T, err)
	hears("the end of its session", id)
	w.newSession()
	id = runs()
	w.remove()
	if got, err := w.check(id); err != nil || got.Result != "stopped" {
		w.Errorf("after a removal: %+v, %v", got, err)
	}
}

// endedBy checks a request as it is stored after end, before any other call
// could settle it, and what its computer and its owner hear of it.
func (w *keyWorld) endedBy(end, id, want string) {
	w.Helper()
	w.stored(id, keydomain.RequestClosed, want)
	if got, err := w.check(id); err != nil || got.State != "closed" || got.Result != want || got.Sealed != "" {
		w.Errorf("the computer hears of a %s: %+v, %v", end, got, err)
	}
	if got, err := w.start(id, aStart(keywire.Run, 9)); err != nil || got.Authorized || got.State != "closed" {
		w.Errorf("a start after a %s: %+v, %v", end, got, err)
	}
	_, err := w.answer(id, 0)
	w.refused("an answer after a "+end, err, kernel.KindConflict, kernel.ReasonClosed)
}

func keyBlockAndRemove(w *keyWorld) {
	w.allowed()
	for _, end := range []string{"block", "remove"} {
		for state, want := range map[keydomain.RequestState]string{keydomain.RequestWaiting: "ended", keydomain.RequestSent: "stopped", keydomain.RequestLive: "stopped"} {
			id := w.at(state, keywire.Hour)
			if end == "block" {
				_, err := w.block()
				must(w.T, err)
				must(w.T, w.approve(w.looked().Round, true)) // allowing it revives nothing
			} else {
				w.remove()
			}
			w.endedBy(end, id, want)
			if end == "remove" {
				w.fresh()
				w.allowed()
			}
			w.pass(time.Hour)
		}
	}
}

// Of what a removed computer asked only the time and the end are left, also
// once the computer paired again.
func keyRemovedRows(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestLive, keywire.Hour)
	w.started(id, aStart(keywire.Automatic, 1))
	if got := w.stands(id, "live", ""); got.Removed || got.Request == "" || got.Sig == "" || len(got.Runs) != 1 || got.HelperID != helperName(w.helper) {
		w.Errorf("before the removal: %+v", got)
	}
	blank := func(what string, helper string) {
		w.Helper()
		list, err := w.svc.Requests(w.ctx, w.person)
		must(w.T, err)
		for _, got := range append(list, w.stands(id, "closed", "stopped")) {
			if !got.Removed || got.Request != "" || got.Sig != "" || len(got.Runs) != 0 || got.HelperID != helper || got.Name != "vm" || got.Closed.IsZero() {
				w.Errorf("%s: %+v", what, got)
			}
		}
	}
	first := helperName(w.helper)
	w.remove()
	blank("after the removal", first)
	w.fresh()
	w.allowed()
	blank("after pairing again", helperName(w.helper))
}

// Removing the computer itself among the devices ends its use of keys in the
// same step, and for good.
func keyRemovedComputer(w *keyWorld) {
	ids := map[string]string{}
	w.allowed()
	for name, state := range map[string]keydomain.RequestState{"ONE": keydomain.RequestSent, "TWO": keydomain.RequestLive, "THREE": keydomain.RequestWaiting} {
		id := w.ask(named(name))
		if state != keydomain.RequestWaiting {
			_, err := w.answer(id, keywire.QuarterHour)
			must(w.T, err)
		}
		if state == keydomain.RequestLive {
			_, err := w.check(id)
			must(w.T, err)
			w.started(id, aStart(keywire.Run, 1))
		}
		ids[name] = id
	}
	must(w.T, w.store.Access().InTx(w.ctx, func(r accessRepo) error {
		if err := r.LockRequests(w.ctx, owner, w.agent.MachineID); err != nil {
			return err
		}
		if err := r.RemoveMachine(w.ctx, owner, w.agent.MachineID, w.clock.Now()); err != nil {
			return err
		}
		_, err := r.EndMachineAccess(w.ctx, owner, w.agent.MachineID, w.clock.Now())
		return err
	}))
	for name, want := range map[string]string{"ONE": "stopped", "TWO": "stopped", "THREE": "ended"} {
		if q, err := w.store.Keys().KeyRequest(w.ctx, owner, ids[name]); err != nil || q.State != keydomain.RequestClosed || q.Result != want || q.Sealed != "" {
			w.Errorf("%s as stored: %s %q, %v", name, q.State, q.Result, err)
		}
		if got := w.stands(ids[name], "closed", want); !got.Removed {
			w.Errorf("%s doesn't say that its computer is gone", name)
		}
	}
	w.refused("a report", w.report(ids["TWO"], 1, keywire.Worked, 0), kernel.KindConflict, kernel.ReasonNotPaired)
	if got := w.helperRow(); got.State != "removed" || got.Round != 2 {
		w.Errorf("the computer: %+v", got)
	}
	_, err := w.pair(w.helper)
	w.refused("pairing a removed computer", err, kernel.KindUnauthorized, "")
	w.refused("allowing it", w.approve(2, true), kernel.KindConflict, "")
}
