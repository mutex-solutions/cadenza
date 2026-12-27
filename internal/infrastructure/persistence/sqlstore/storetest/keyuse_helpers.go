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

func keyPairingAgain(w *keyWorld) {
	w.allowed()
	first := w.helperRow()
	w.pass(time.Minute)
	if got, err := w.pair(w.helper); err != nil || got.State != "approved" {
		w.Errorf("the same helper again: %+v, %v", got, err)
	}
	if got := w.helperRow(); got.Statement == first.Statement || got.Round != 1 {
		w.Errorf("after pairing again: round %d, a new statement %t", got.Round, got.Statement != first.Statement)
	}
	other := ed25519.NewKeyFromSeed([]byte(strings.Repeat("b", ed25519.SeedSize)))
	_, err := w.pair(other)
	w.refused("another helper", err, kernel.KindConflict, kernel.ReasonPaired)
	_, err = w.block()
	must(w.T, err)
	if got, err := w.pair(w.helper); err != nil || got.State != "blocked" {
		w.Errorf("a blocked helper pairs again: %+v, %v", got, err)
	}
	_, err = w.pair(other)
	w.refused("another helper on a blocked computer", err, kernel.KindConflict, kernel.ReasonPaired)
	w.remove()
	if got, err := w.pair(other); err != nil || got.State != "pending" {
		w.Errorf("another helper after the removal: %+v, %v", got, err)
	}
	if got := w.helperRow(); got.Round != 3 {
		w.Errorf("round %d after one block and one removal, want 3", got.Round)
	}
	_, err = w.tryAsk()
	w.refused("the helper from before asks", err, kernel.KindConflict, kernel.ReasonNotPaired)
	_, err = w.svc.Approve(w.ctx, w.person, w.agent.MachineID, keyuse.Approval{Helper: helperName(other), Round: 3, Warn: "no"})
	must(w.T, err)
	_, err = w.tryAsk()
	w.refused("the helper from before asks, while another is allowed", err, kernel.KindForbidden, kernel.ReasonBadSignature)
}

func keyPairingRefused(w *keyWorld) {
	for what, change := range map[string]func(*keywire.Pair){
		"another server":        func(p *keywire.Pair) { p.Server = "https://other.test" },
		"another account":       func(p *keywire.Pair) { p.Account = "o_2" },
		"another computer":      func(p *keywire.Pair) { p.Machine = kernel.NewID("m") },
		"a name without an end": func(p *keywire.Pair) { p.User = strings.Repeat("u", 4096) },
	} {
		statement, sig := w.pairing(w.helper, change)
		_, err := w.svc.PairHelper(w.ctx, w.agent, statement, sig)
		w.refused(what, err, kernel.KindInvalid, "")
	}
	for seconds, fine := range map[int64]bool{-121: false, -120: true, 120: true, 121: false} {
		statement, sig := w.pairing(w.helper, func(p *keywire.Pair) { p.At += seconds })
		_, err := w.svc.PairHelper(w.ctx, w.agent, statement, sig)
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
		_, err := w.svc.PairHelper(w.ctx, w.agent, statement, sig)
		w.refused("signed with "+what, err, kernel.KindForbidden, kernel.ReasonBadSignature)
	}
}

func keyPairingWithoutSession(w *keyWorld) {
	_, err := w.store.Access().RevokeAgentSession(w.ctx, owner, w.agent.SessionID, w.clock.Now())
	must(w.T, err)
	_, err = w.pair(w.helper)
	w.refused("pairing from a session that ended", err, kernel.KindUnauthorized, "")
	if rows, err := w.svc.Helpers(w.ctx, owner); err != nil || len(rows) != 0 {
		w.Errorf("%d computers, %v", len(rows), err)
	}
	w.newSession()
	w.allowed()
	_, err = w.store.Access().RevokeAgentSession(w.ctx, owner, w.agent.SessionID, w.clock.Now())
	must(w.T, err)
	_, err = w.tryAsk()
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
	conflict("allowing again what is allowed", 1, true, "approved")
	conflict("an approval without a round", 0, false, "approved")
	for range 2 { // blocking twice is blocking once
		if state, err := w.block(); err != nil || state != "blocked" {
			w.Fatalf("block: %q, %v", state, err)
		}
	}
	conflict("a late approval after a block", 1, false, "blocked")
	conflict("an ordinary approval of a blocked computer", 2, false, "blocked")
	conflict("allowing again, of the round before", 1, true, "blocked")
	must(w.T, w.approve(2, true))
	_, err := w.block()
	must(w.T, err)
	conflict("allowing again, meant for the block before", 2, true, "blocked")
	w.remove()
	w.remove()
	conflict("a late approval after a removal", 3, true, "removed")
	conflict("an approval of a removed computer", 4, false, "removed")
	conflict("allowing a removed computer again", 4, true, "removed")
	_, err = w.block()
	w.refused("blocking a removed computer", err, kernel.KindConflict, "")
	_, err = w.pair(w.helper)
	must(w.T, err)
	conflict("a late approval after pairing again", 3, false, "pending")
	_, err = w.block()
	w.refused("blocking a computer nobody allowed", err, kernel.KindConflict, "")
	must(w.T, w.approve(4, false))

	for what, in := range map[string]keyuse.Approval{"another helper": {Helper: "0011223344556677", Round: 4, Warn: "no"}} {
		_, err := w.svc.Approve(w.ctx, w.person, w.agent.MachineID, in)
		w.refused("approving "+what, err, kernel.KindConflict, "")
		_, err = w.svc.Block(w.ctx, owner, w.agent.MachineID, in.Helper)
		w.refused("blocking "+what, err, kernel.KindConflict, "")
	}
	_, err = w.svc.Approve(w.ctx, w.person, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: 4, Warn: "maybe"})
	w.refused("an unknown warning", err, kernel.KindInvalid, "")
}

func keyBlockAndRemove(w *keyWorld) {
	w.allowed()
	round := 1
	for _, end := range []string{"block", "remove"} {
		for state, want := range map[keydomain.RequestState][2]string{keydomain.RequestWaiting: {"closed", "cancelled"}, keydomain.RequestSent: {"closed", "cancelled"},
			keydomain.RequestLive: {"stopping", ""}, keydomain.RequestStopping: {"stopping", ""}} {
			id := w.at(state)
			if end == "block" {
				_, err := w.block()
				must(w.T, err)
			} else {
				w.remove()
				_, err := w.pair(w.helper)
				must(w.T, err)
			}
			round++
			// As stored, before any other call could settle it.
			if q, err := w.store.Keys().KeyRequest(w.ctx, owner, id); err != nil || string(q.State) != want[0] || q.Result != want[1] || q.Sealed != "" {
				w.Errorf("%s while %s: %s %q, %v; want %v", end, state, q.State, q.Result, err, want)
			}
			must(w.T, w.approve(round, end == "block"))
			w.stands(id, want[0], want[1], false) // allowing it revives nothing
			if want[0] == "stopping" {
				if got, err := w.end(id, 1, 200, keywire.EndStop); err != nil || got.Result != "stop" {
					w.Errorf("the end of a helper after %s: %+v, %v", end, got, err)
				}
			}
			if _, err := w.answer(id); !kernel.HasReason(err, kernel.ReasonClosed) {
				w.Errorf("an answer after %s: %v", end, err)
			}
		}
	}
}

// A removed helper can still say how its request ended.
func keyRemovedHelperEnds(w *keyWorld) {
	w.allowed()
	id := w.at(keydomain.RequestLive)
	w.remove()
	if got, err := w.check(id, 1, 200); err != nil || got.State != "stopping" {
		w.Errorf("a removed helper checks: %+v, %v", got, err)
	}
	if got, err := w.end(id, 1, 200, keywire.EndStop); err != nil || got.State != "closed" {
		w.Errorf("a removed helper ends: %+v, %v", got, err)
	}
	w.stands(id, "closed", "stop", false)
}

func keyWarningsStay(w *keyWorld) {
	w.allowed()
	id := w.ask()
	warn := func(round int, a keywire.Admin, want keywire.Admin) {
		w.Helper()
		got, err := w.svc.Approve(w.ctx, w.person, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: round, Warn: a})
		if err != nil || got.Warned != want {
			w.Errorf("approved with %q: %+v, %v; want %q", a, got, err, want)
		}
	}
	warn(1, "unknown", "unknown")
	if got := w.stands(id, "waiting", "", false); got.Warned != "unknown" {
		w.Errorf("the open request warns %q", got.Warned)
	}
	_, err := w.answer(id)
	w.refused("an answer below an older warning", err, kernel.KindConflict, kernel.ReasonStale)
	w.stands(id, "waiting", "", false)
	_, err = w.svc.Answer(w.ctx, w.person, id, keyuse.Answer{Sealed: w.sealed})
	w.refused("an answer that names no warning", err, kernel.KindInvalid, "")
	_, err = w.svc.Answer(w.ctx, w.person, id, keyuse.Answer{Sealed: w.sealed, SeenWarn: "yes"}) // the device knew more
	must(w.T, err)
	_, err = w.end(id, 0, 0, keywire.EndExit)
	must(w.T, err)

	yes, request, sig := w.aRequest(func(r *keywire.Request) { r.Admin = keywire.AdminYes })
	if got, err := w.svc.Ask(w.ctx, w.agent, request, sig); err != nil || got.Warned != "yes" {
		w.Errorf("a helper that says yes: %+v, %v", got, err)
	}
	if got := w.stands(id, "closed", "exit", false); got.Warned != "unknown" {
		w.Errorf("the closed request warns %q now", got.Warned)
	}
	warn(1, "no", "yes")
	w.stands(yes, "waiting", "", false)
	w.remove()
	if got, err := w.pair(w.helper); err != nil || got.Warned != "yes" {
		w.Errorf("the same helper after a removal: %+v, %v", got, err)
	}
	warn(2, "no", "yes")
	w.remove()
	if got, err := w.pair(ed25519.NewKeyFromSeed([]byte(strings.Repeat("b", ed25519.SeedSize)))); err != nil || got.Warned != "no" {
		w.Errorf("another helper: %+v, %v", got, err)
	}
}
