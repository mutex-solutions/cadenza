package httpapi_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The numbers before a first share over HTTP: for the owner, never for
// somebody who may edit, and without what the check found.
func TestFirstShareOverHTTP(t *testing.T) {
	w := newOwnersArtifact(t)
	path := "/api/v1/artifacts/" + w.page + "/first-share"
	var got spec.FirstShare
	w.mustCall(t, "GET", path, w.ownerToken, nil, &got)
	if want := (spec.FirstShare{Versions: 1, Files: 1, Comments: 1, Check: spec.SecretCheck{State: "clean"}}); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
	password := "hunter2" + "hunter2"
	note, _ := w.sharedNote(t, w.ownerToken, "Login")
	w.mustCall(t, "POST", "/api/v1/drafts", w.ownerToken, spec.DraftInput{ArtifactID: note, Title: "Login", Live: true, BaseVersion: 1,
		Body: "password=" + password}, nil)
	raw := w.answer(t, "GET", "/api/v1/artifacts/"+note+"/first-share", w.ownerToken)
	if !strings.Contains(raw, `"check":{"state":"found","kind":"assignment","where":"draft"}`) || strings.Contains(raw, password) {
		t.Errorf("a password in the draft: %s", raw)
	}
	for who, token := range map[string]string{"Eve, who may edit": w.eveToken, "an agent of the owner": w.agentKey, "nobody": ""} {
		if got := w.answer(t, "GET", path, token); strings.HasPrefix(got, "2") {
			t.Errorf("%s: %s", who, got)
		}
	}
}
