package storetest

import (
	"crypto/ed25519"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// Allowing the helper that took a removed one's place says nothing about the
// request the removed one is still ending: its warning stays.
func keyWarningOfAnotherHelper(w *keyWorld) {
	w.allowed()
	id, request, sig := w.aRequest(func(r *keywire.Request) { r.Admin = keywire.AdminUnknown })
	_, err := w.svc.Ask(w.ctx, w.agent, request, sig)
	must(w.T, err)
	_, err = w.svc.Approve(w.ctx, w.person, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: 1, Warn: keywire.AdminYes})
	must(w.T, err)
	_, err = w.svc.Answer(w.ctx, w.person, id, keyuse.Answer{Sealed: w.sealed, SeenWarn: keywire.AdminYes})
	must(w.T, err)
	_, err = w.check(id, 0, 0)
	must(w.T, err)
	w.remove()
	other := ed25519.NewKeyFromSeed([]byte(strings.Repeat("b", ed25519.SeedSize)))
	_, err = w.pair(other)
	must(w.T, err)
	if got := w.stands(id, string(keydomain.RequestStopping), "", false); got.Warned != keywire.AdminYes {
		w.Errorf("after another helper paired the request warns %q, want yes", got.Warned)
	}
	_, err = w.svc.Approve(w.ctx, w.person, w.agent.MachineID, keyuse.Approval{Helper: helperName(other), Round: 2, Warn: keywire.AdminNo})
	must(w.T, err)
	if got := w.stands(id, string(keydomain.RequestStopping), "", false); got.Warned != keywire.AdminYes {
		w.Errorf("after another helper was allowed the request warns %q, want yes", got.Warned)
	}
	_, err = w.end(id, 1, 200, keywire.EndStop)
	must(w.T, err)
	if got := w.stands(id, "closed", keywire.EndStop, false); got.Warned != keywire.AdminYes {
		w.Errorf("the closed request warns %q, want yes", got.Warned)
	}
}

// A helper that comes back after another one took its place starts without a
// warning, but the request it is still ending keeps its own. What is known
// about one helper doesn't show on another's request either.
func keyWarningOfAHelperThatCameBack(w *keyWorld) {
	w.allowed()
	first, request, sig := w.aRequest(func(r *keywire.Request) { r.Admin = keywire.AdminUnknown })
	_, err := w.svc.Ask(w.ctx, w.agent, request, sig)
	must(w.T, err)
	_, err = w.svc.Answer(w.ctx, w.person, first, keyuse.Answer{Sealed: w.sealed, SeenWarn: keywire.AdminUnknown})
	must(w.T, err)
	_, err = w.check(first, 0, 0)
	must(w.T, err)
	allow := func(k ed25519.PrivateKey, round int, warn, want keywire.Admin) {
		w.Helper()
		w.remove()
		_, err := w.pair(k)
		must(w.T, err)
		_, err = w.svc.Approve(w.ctx, w.person, w.agent.MachineID, keyuse.Approval{Helper: helperName(k), Round: round, Warn: warn})
		must(w.T, err)
		if got := w.stands(first, string(keydomain.RequestStopping), "", false); got.Warned != want {
			w.Errorf("after helper %s was allowed with %q the request warns %q, want %s", helperName(k), warn, got.Warned, want)
		}
	}
	other := ed25519.NewKeyFromSeed([]byte(strings.Repeat("b", ed25519.SeedSize)))
	allow(other, 2, keywire.AdminYes, keywire.AdminUnknown)
	allow(w.helper, 3, keywire.AdminNo, keywire.AdminUnknown)
}
