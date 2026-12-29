package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Settings of the account with the stopped address shows the stop and lifts
// it; other accounts, agents and visitors neither see nor lift it.
func TestSettingsShowsAndLiftsStoppedInvites(t *testing.T) {
	e := testkit.New(t)
	_, ownerTok := e.Public(t)
	h := harnessFor(t, e, nil)
	id, tok := e.Member(t, "mai@example.com", account.RoleMember)
	start, err := e.Access.PairStart(ctx, "laptop", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	must(t, err)
	_, err = e.Access.PairApprove(ctx, id, start.Code, "laptop")
	must(t, err)
	poll, err := e.Access.PairPoll(ctx, start.PairID, start.Secret)
	must(t, err)
	agentTok, _ := e.Session(t, poll.MachineKey, "s1")
	const stopped, allow = "/api/v1/account/invites-stopped", "/api/v1/account/invites-allow"
	sees := func(token, want string) {
		t.Helper()
		var out spec.StoppedInvites
		if code, body := h.call(t, "GET", stopped, token, nil, &out); code != http.StatusOK || out.Email != want {
			t.Fatalf("stopped invites: %d %+v %q, want %q", code, body, out.Email, want)
		}
	}
	sees(tok, "")
	must(t, e.Accounts.StopInvitesTo(ctx, "mai@example.com"))
	sees(tok, "mai@example.com")
	sees(ownerTok, "")

	in := spec.AllowInvitesInput{Email: "mai@example.com"}
	for token, want := range map[string]int{ownerTok: http.StatusConflict, agentTok: http.StatusForbidden, "": http.StatusUnauthorized} {
		if code, _ := h.call(t, "POST", allow, token, in, nil); code != want {
			t.Errorf("allowed by another caller: %d, want %d", code, want)
		}
	}
	for token, want := range map[string]int{agentTok: http.StatusForbidden, "": http.StatusUnauthorized} {
		if code, _ := h.call(t, "GET", stopped, token, nil, nil); code != want {
			t.Errorf("read by another caller: %d, want %d", code, want)
		}
	}
	sees(tok, "mai@example.com")
	h.mustCall(t, "POST", allow, tok, in, nil)
	sees(tok, "")
}
