package httpapi_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// opens reports what Eve gets when she opens the owner's page.
func (w *ownersArtifact) opens(t *testing.T) string {
	t.Helper()
	return w.answer(t, "GET", "/api/v1/threads/"+w.page, w.eveToken)
}

// A block puts Eve out of everything of the owner's. Taking the block away
// later gives her nothing back: the owner gave nothing anew.
func TestTakingABlockAwayOpensNothingAgain(t *testing.T) {
	w := newOwnersArtifact(t)
	if got := w.opens(t); !strings.HasPrefix(got, "200") {
		t.Fatalf("Eve is in: %s", got)
	}
	if err := w.Sharing.Block(t.Context(), w.owner, string(w.eve), true); err != nil {
		t.Fatal(err)
	}
	if got := w.opens(t); !strings.HasPrefix(got, "404") {
		t.Fatalf("blocked: %s", got)
	}
	if err := w.Sharing.Block(t.Context(), w.owner, string(w.eve), false); err != nil {
		t.Fatal(err)
	}
	if got := w.opens(t); !strings.HasPrefix(got, "404") {
		t.Errorf("the block is gone and Eve reads the artifact again, though nobody gave it to her anew: %.80s", got)
	}
}

// Somebody the owner removed stays out through every link: what Accept of a
// link writes never puts "in" over "removed". Only the owner's own giving does.
func TestALinkNeverBringsBackSomebodyRemoved(t *testing.T) {
	w := newOwnersArtifact(t)
	w.place(t, w.owner, w.page, w.eve, librarydomain.RoleEdit, librarydomain.ShareRemoved)
	if got := w.opens(t); !strings.HasPrefix(got, "404") {
		t.Fatalf("removed: %s", got)
	}
	// A refusal and a quiet no are both right; being in is not.
	_ = w.Store.Sharing().SaveSharePerson(t.Context(), sharing.SharePerson{Owner: w.owner, ArtifactID: w.page, Person: w.eve,
		Role: librarydomain.RoleView, State: librarydomain.ShareIn, CameBy: sharing.CameByLink, CreatedAt: testkit.Start, AcceptedAt: testkit.Start})
	if got := w.opens(t); !strings.HasPrefix(got, "404") {
		t.Errorf("a link's Accept brought back somebody who was removed: %.80s", got)
	}
	// The owner gives again, by name: now she is in.
	w.place(t, w.owner, w.page, w.eve, librarydomain.RoleView, librarydomain.ShareIn)
	if got := w.opens(t); !strings.HasPrefix(got, "200") {
		t.Errorf("the owner gave it again: %.80s", got)
	}
}

// Who runs the server opens no artifact they were not given, and a suspended
// person opens none they were.
func TestTheServersOwnerAndASuspendedPerson(t *testing.T) {
	h := newHarnessWith(t, nil)
	admin, adminToken := h.Public(t)
	chi, chiToken := h.Person(t, "chi")
	mai, maiToken := h.Person(t, "mai")
	note, file := h.sharedNote(t, chiToken, "Trip")
	h.place(t, chi, note, mai, librarydomain.RoleView, librarydomain.ShareIn)
	madeUp := kernel.NewID("t")
	for _, path := range []string{"/api/v1/threads/{id}", "/api/v1/artifacts/{id}/sharing", "/api/v1/artifacts/{id}/note",
		"/api/v1/artifacts/{id}/files/" + file, "/api/v1/artifacts/{id}/trace", "/api/v1/artifacts/{id}/first-share"} {
		theirs := h.answer(t, "GET", strings.ReplaceAll(path, "{id}", note), adminToken)
		none := h.answer(t, "GET", strings.ReplaceAll(path, "{id}", madeUp), adminToken)
		if !strings.HasPrefix(theirs, "404") || strings.ReplaceAll(theirs, note, "ID") != strings.ReplaceAll(none, madeUp, "ID") {
			t.Errorf("%s by who runs the server: %s\nof a made-up one: %s", path, theirs, none)
		}
	}
	if got := h.answer(t, "GET", "/api/v1/threads/"+note, maiToken); !strings.HasPrefix(got, "200") {
		t.Fatalf("Mai is in: %s", got)
	}
	if err := h.Accounts.Suspend(t.Context(), admin, mai, account.SuspendInput{Suspended: true}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/threads/" + note, "/api/v1/artifacts/" + note + "/files/" + file, "/api/v1/artifacts/" + note + "/note"} {
		if got := h.answer(t, "GET", path, maiToken); strings.HasPrefix(got, "2") || strings.Contains(got, "first version") {
			t.Errorf("%s by Mai, suspended: %s", path, got)
		}
	}
}

// What Eve did on the owner's artifact shows in none of her own lists, and
// none of the owner's.
func TestAnInvitedPersonsMarksNameNothingInTheirLists(t *testing.T) {
	w := newOwnersArtifact(t)
	before := w.kept(t)
	w.mustCall(t, "POST", "/api/v1/threads/"+w.page+"/read", w.eveToken, nil, nil)
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/star", w.eveToken, nil, nil)
	for _, e := range ownerCalls(false) {
		got := w.answer(t, e.Method, e.Path, w.eveToken)
		for kind, id := range w.ids {
			if strings.Contains(got, id) {
				t.Errorf("%s names %s of the owner: %s", e.Name, kind, got)
			}
		}
		if strings.Contains(got, ownerPlan) || strings.Contains(got, "vm-03") {
			t.Errorf("%s holds a title or a computer of the owner: %s", e.Name, got)
		}
	}
	if after := w.kept(t); after != before {
		t.Errorf("the owner's things changed:\n%s\nwere:\n%s", after, before)
	}
}

// The owner still reads the trace when somebody it names has deleted their
// account.
func TestTheTraceOutlivesAnAccount(t *testing.T) {
	w := newOwnersArtifact(t)
	err := w.Store.Library().AddTrace(t.Context(), library.TraceLine{Owner: w.owner, ArtifactID: w.page,
		By: library.ByPerson(kernel.OwnerID(kernel.NewID("a"))), Action: librarydomain.TraceRenamed, At: testkit.Start})
	if err != nil {
		t.Fatal(err)
	}
	if got := w.answer(t, "GET", "/api/v1/artifacts/"+w.page+"/trace", w.ownerToken); !strings.HasPrefix(got, "200") {
		t.Errorf("the trace, with a line by an account that is gone: %.160s", got)
	}
}
