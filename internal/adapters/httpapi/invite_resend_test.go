package httpapi_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

// The server says that it resends in one step, and does. An older app's two
// calls work as before.
func TestResendingAnInvite(t *testing.T) {
	e := testkit.New(t)
	_, tok := e.Public(t)
	h := harnessFor(t, e, nil)
	var v spec.Version
	h.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	if !slices.Contains(v.Features, "invite-resend") {
		t.Errorf("the server doesn't name invite-resend: %v", v.Features)
	}
	const path = "/api/v1/invites"
	body := map[string]string{"email": "mai@acme.dev", "role": "member"}
	var first, second, third spec.InviteOutput
	h.mustCall(t, "POST", path, tok, body, &first)

	h.mustCall(t, "DELETE", path+"/"+first.ID, tok, nil, nil)
	h.mustCall(t, "POST", path, tok, body, &second)

	body["resends"] = second.ID
	if code, answer := h.call(t, "POST", path, tok, body, &third); code != http.StatusOK {
		t.Fatalf("resending in one step: %d %+v", code, answer)
	}
	var list spec.InviteList
	h.mustCall(t, "GET", path, tok, nil, &list)
	if len(list.Invites) != 1 || list.Invites[0].ID != third.ID {
		t.Errorf("pending: %+v, want only %s", list.Invites, third.ID)
	}
}
