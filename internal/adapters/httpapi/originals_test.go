package httpapi_test

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// place puts a person where they stand with an owner's artifact.
func (h *harness) place(t *testing.T, owner kernel.OwnerID, id string, person kernel.OwnerID, role, state string) {
	t.Helper()
	err := h.Store.Sharing().SaveSharePerson(t.Context(), sharing.SharePerson{Owner: owner, ArtifactID: id, Person: person, Role: role, State: state,
		CameBy: sharing.CameByHandle, CreatedAt: testkit.Start, AcceptedAt: testkit.Start})
	if err != nil {
		t.Fatal(err)
	}
}

// sharedNote makes a note with a file and one version as token's account, and
// returns the note and the file's hash.
func (h *harness) sharedNote(t *testing.T, token, title string) (id, file string) {
	t.Helper()
	data := []byte("pixels of " + title)
	ref := media.FileRef{SHA256: sha(string(data)), Size: int64(len(data)), Type: media.TypePNG, Name: "plan.png"}
	h.upload(t, token, ref, data)
	var d spec.DraftOutput
	h.mustCall(t, "POST", "/api/v1/drafts", token, spec.DraftInput{Title: title, Body: "the first version", Files: []media.FileRef{ref}}, &d)
	var p spec.PublishOutput
	h.mustCall(t, "POST", "/api/v1/drafts/"+d.ID+"/publish", token, nil, &p)
	return p.ArtifactID, ref.SHA256
}

// standing is one way to stand with an artifact.
type standing struct {
	name, token, id, file string
	// role is what it lets them do; "" is nothing at all.
	role string
}

// standings are everybody the calls for invited people can meet: Chi's note,
// and who asks for it.
func standings(t *testing.T, h *harness) []standing {
	t.Helper()
	ctx := t.Context()
	admin, _ := h.Public(t)
	chi, chiToken := h.Person(t, "chi")
	note, file := h.sharedNote(t, chiToken, "Trip")
	out := []standing{{"the owner", chiToken, note, file, librarydomain.RoleOwner}}
	add := func(name, id, file string, owner kernel.OwnerID, role, state, may string) (kernel.OwnerID, string) {
		who, token := h.Person(t, fmt.Sprintf("p%d", len(out)))
		if state != "" {
			h.place(t, owner, id, who, role, state)
		}
		out = append(out, standing{name, token, id, file, may})
		return who, token
	}
	in := func(name, role, may string) kernel.OwnerID {
		who, _ := add(name, note, file, chi, role, librarydomain.ShareIn, may)
		return who
	}
	in("may edit", librarydomain.RoleEdit, librarydomain.RoleEdit)
	in("may view", librarydomain.RoleView, librarydomain.RoleView)
	in("has a role nobody knows", "admin", "")
	in("has the owner's role", librarydomain.RoleOwner, "")
	for _, state := range []string{librarydomain.ShareInvited, librarydomain.ShareDeclined, librarydomain.ShareRemoved, librarydomain.ShareLeft, "unknown"} {
		add(state, note, file, chi, librarydomain.RoleEdit, state, "")
	}
	add("a stranger", note, file, chi, "", "", "")

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(h.Sharing.Block(ctx, chi, string(in("blocked by the owner", librarydomain.RoleEdit, "")), true))
	must(h.Sharing.Block(ctx, in("blocked the owner", librarydomain.RoleEdit, ""), string(chi), true))

	down, downFile := h.sharedNote(t, chiToken, "Taken down")
	_, err := h.Store.Sharing().TakeDownArtifact(ctx, chi, down, testkit.Start)
	must(err)
	add("of an artifact taken down", down, downFile, chi, librarydomain.RoleEdit, librarydomain.ShareIn, "")
	gone, goneFile := h.sharedNote(t, chiToken, "Deleted")
	add("of a deleted artifact", gone, goneFile, chi, librarydomain.RoleEdit, librarydomain.ShareIn, "")
	must(h.Library.Delete(ctx, chi, gone))
	back, backFile := h.sharedNote(t, chiToken, "Deleted and back")
	add("of an artifact deleted and brought back", back, backFile, chi, librarydomain.RoleEdit, librarydomain.ShareIn, "")
	must(h.Library.Delete(ctx, chi, back))
	must(h.Library.Restore(ctx, chi, back))

	dung, dungToken := h.Person(t, "dung")
	closed, closedFile := h.sharedNote(t, dungToken, "Of a suspended owner")
	add("of a suspended owner", closed, closedFile, dung, librarydomain.RoleEdit, librarydomain.ShareIn, "")
	must(h.Accounts.Suspend(ctx, admin, dung, account.SuspendInput{Suspended: true}))
	return out
}

// sharedCalls has one call for every GuardShared endpoint: what follows its
// path's id, and a word its answer to an invited person holds.
var sharedCalls = map[string]string{
	"thread-view":       `"title":"`,
	"star":              "",
	"unstar":            "",
	"thread-read":       "",
	"sharing":           `"role":"`,
	"member-agents-set": "",
	"member-file":       `"url":"`,
	"note-text":         `"body":"the first version"`,
	// The owner is refused: leavesAnd.
	"shared-leave": "",
	// The owner is refused here too.
	"shared-artifact-report": "",
}

// leavesAnd puts who back where they stood after they left an artifact, and
// reports whether got is the right answer to who asked to leave.
func (h *harness) leavesAnd(t *testing.T, who standing, got string) bool {
	t.Helper()
	if who.role == librarydomain.RoleOwner {
		return strings.HasPrefix(got, "400")
	}
	p, err := h.Store.Sharing().GetSharePerson(t.Context(), who.id, h.accountOf(t, who.token))
	if err != nil || p.State != librarydomain.ShareLeft {
		t.Errorf("%s left and stands at %+v (%v)", who.name, p, err)
	}
	h.place(t, p.Owner, p.ArtifactID, p.Person, p.Role, librarydomain.ShareIn)
	return strings.HasPrefix(got, "20")
}

// opens reports whether got is the right answer to who may make a call.
func (h *harness) opens(t *testing.T, call string, who standing, got, says string) bool {
	t.Helper()
	if call == "shared-leave" {
		return h.leavesAnd(t, who, got)
	}
	if (call == "shared-artifact-report" || call == "member-agents-set") && who.role == librarydomain.RoleOwner {
		return strings.HasPrefix(got, "400")
	}
	return strings.HasPrefix(got, "20") && strings.Contains(got, says)
}

func (h *harness) accountOf(t *testing.T, token string) kernel.OwnerID {
	t.Helper()
	p, err := h.Access.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return p.Owner
}

// Sessions have their own role table in TestMemberAgentRoutesByRole.
func sharedPersonCall(e spec.Endpoint) bool {
	return e.Guard == spec.GuardShared && e.Auth != spec.AuthSession
}

// Every call open to invited people, by everybody: it opens for who has the
// least role the spec gives it or more, and to all the others, those with a
// lesser role too, the artifact answers exactly as one that was never there.
func TestEverySharedCallByEverybody(t *testing.T) {
	t.Parallel()
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	all := standings(t, h)
	guarded := 0
	for _, e := range spec.Endpoints {
		if !sharedPersonCall(e) {
			continue
		}
		guarded++
		if _, ok := whoEdits[e.Name]; ok {
			guarded--
			continue // TestWhoWritesInAnArtifact
		}
		says, ok := sharedCalls[e.Name]
		if !ok {
			t.Errorf("%s is open to invited people and has no row in sharedCalls", e.Name)
			continue
		}
		wantAuth := spec.AuthOwner
		if e.Name == "member-file" {
			wantAuth = spec.AuthAny
		}
		if e.Auth != wantAuth || !strings.Contains(e.Path, "{id}") {
			t.Errorf("%s: an artifact's call for signed-in people, got %q %s", e.Name, e.Auth, e.Path)
		}
		for _, who := range all {
			path := func(id string) string { return strings.NewReplacer("{id}", id, "{sha256}", who.file).Replace(e.Path) }
			got := h.answer(t, e.Method, path(who.id), who.token)
			if librarydomain.RoleMay(who.role, e.Role) {
				if !h.opens(t, e.Name, who, got, says) {
					t.Errorf("%s by %s: %s", e.Name, who.name, got)
				}
				continue
			}
			madeUp := kernel.NewID("t")
			none := h.answer(t, e.Method, path(madeUp), who.token)
			if !strings.HasPrefix(got, "404") || strings.ReplaceAll(got, who.id, "ID") != strings.ReplaceAll(none, madeUp, "ID") {
				t.Errorf("%s by %s: %s\nof one that was never there: %s", e.Name, who.name, got, none)
			}
		}
		if got := h.answer(t, e.Method, strings.NewReplacer("{id}", all[0].id, "{sha256}", all[0].file).Replace(e.Path), ""); !strings.HasPrefix(got, "401") {
			t.Errorf("%s signed out: %s", e.Name, got)
		}
	}
	if guarded != len(sharedCalls) {
		t.Errorf("%d endpoints are open to invited people, sharedCalls has %d", guarded, len(sharedCalls))
	}
}

// The role in the spec is what refuses: each call, once it asks for editing,
// is closed to somebody who may only view and open to who may edit.
func TestTheLeastRoleOfACallIsAsked(t *testing.T) {
	for i, e := range spec.Endpoints {
		if e.Guard == spec.GuardShared {
			spec.Endpoints[i].Role = spec.RoleEdit
			t.Cleanup(func() { spec.Endpoints[i].Role = e.Role })
		}
	}
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	all := standings(t, h)
	for _, e := range spec.Endpoints {
		if _, ok := whoEdits[e.Name]; ok || !sharedPersonCall(e) {
			continue
		}
		for _, who := range all {
			got := h.answer(t, e.Method, strings.NewReplacer("{id}", who.id, "{sha256}", who.file).Replace(e.Path), who.token)
			want := "404"
			if who.role == librarydomain.RoleOwner || who.role == librarydomain.RoleEdit {
				want = "20"
				if h.opens(t, e.Name, who, got, "") {
					continue
				}
			}
			if !strings.HasPrefix(got, want) {
				t.Errorf("%s, for who may edit, by %s: %s", e.Name, who.name, got)
			}
		}
	}
}

// ownersArtifact is an agent's artifact of the server's owner with something
// of every kind in it, and Eve, who may edit it.
type ownersArtifact struct {
	*harness
	owner, eve           kernel.OwnerID
	ownerToken, eveToken string
	agentKey             string
	page, note, file     string
	post, question       string
	// ids is one of every kind of id the owner has.
	ids map[string]string
}

const ownerPlan = "Plan for the private retreat"

func newOwnersArtifact(t *testing.T) *ownersArtifact {
	t.Helper()
	w := &ownersArtifact{harness: newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })}
	w.owner, w.ownerToken = w.Public(t)
	w.Handle(t, w.owner, "ana")
	w.eve, w.eveToken = w.Person(t, "eve")
	var actor library.Actor
	w.agentKey, actor = w.Session(t, w.Machine(t, "vm-03"), "s-1")
	ref := w.UploadAs(t, actor, "a.png", media.TypePNG, []byte("pixels"))
	shown, err := w.Library.Show(t.Context(), actor, library.ShowInput{Title: ownerPlan, Summary: "x", RetryID: "r1",
		Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	ask, err := w.Library.Ask(t.Context(), actor, library.AskInput{Text: "Ship it?", PostID: shown.PostID, RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := w.Library.AddReply(t.Context(), w.owner, library.ReplyInput{PostID: shown.PostID, Kind: spec.ReplyNote, Text: "nice"})
	if err != nil {
		t.Fatal(err)
	}
	w.Person(t, "bao")
	sent, err := w.Sharing.Send(t.Context(), w.owner, shown.ThreadID, sharing.SendInput{To: "@bao"})
	if err != nil {
		t.Fatal(err)
	}
	w.page, w.post, w.question, w.file = shown.ThreadID, shown.PostID, ask.QuestionID, ref.SHA256
	w.note, _ = w.sharedNote(t, w.ownerToken, "Trip")
	var d spec.DraftOutput
	w.mustCall(t, "POST", "/api/v1/drafts", w.ownerToken, spec.DraftInput{ArtifactID: w.note, Title: "Trip", Body: "not for Eve"}, &d)
	w.place(t, w.owner, w.page, w.eve, librarydomain.RoleEdit, librarydomain.ShareIn)
	w.place(t, w.owner, w.note, w.eve, librarydomain.RoleEdit, librarydomain.ShareIn)
	w.ids = w.ownIDs(t, w.ownerToken)
	maps.DeleteFunc(w.ids, func(kind, _ string) bool { return strings.HasPrefix(kind, "o ") }) // people are no secret
	for kind, id := range map[string]string{"page": w.page, "note": w.note, "post": w.post, "question": w.question, "reply": reply.ReplyID,
		"copy": sent.ID, "draft": d.ID, "session": actor.SessionID, "machine": actor.MachineID} {
		w.ids["the "+kind] = id
	}
	return w
}

// asOf is how far the server's own event log is: everybody's calls move it.
var asOf = regexp.MustCompile(`"as_of":\d+`)

// kept is everything the owner sees that a call could change.
func (w *ownersArtifact) kept(t *testing.T) string {
	t.Helper()
	var out strings.Builder
	for _, path := range []string{"/api/v1/threads/" + w.page, "/api/v1/threads/" + w.note, "/api/v1/artifacts/" + w.page + "/copies",
		"/api/v1/artifacts/" + w.page + "/access", "/api/v1/artifacts/" + w.page + "/sharing", "/api/v1/artifacts/" + w.page + "/trace",
		"/api/v1/artifacts/" + w.note + "/trace", "/api/v1/library", "/api/v1/drafts", "/api/v1/grants", "/api/v1/mutes"} {
		out.WriteString(path + " " + w.answer(t, "GET", path, w.ownerToken) + "\n")
	}
	return asOf.ReplaceAllString(out.String(), "")
}

// Being let into an artifact opens the calls for invited people and no other:
// to every other call, whatever Eve names of what she may even edit answers as
// something made up does, and nothing of the owner's changes.
func TestNothingElseOpensToAnInvitedPerson(t *testing.T) {
	t.Parallel()
	w := newOwnersArtifact(t)
	before := w.kept(t)
	same := func(name, method, path, in, kind, id string) {
		t.Helper()
		madeUp := kernel.NewID(strings.SplitN(id, "_", 2)[0])
		put := func(s, id string) string { return strings.ReplaceAll(s, "{id}", id) }
		theirs := w.answerTo(t, method, put(path, id), w.eveToken, put(in, id))
		none := w.answerTo(t, method, put(path, madeUp), w.eveToken, put(in, madeUp))
		if strings.ReplaceAll(theirs, id, "ID") != strings.ReplaceAll(none, madeUp, "ID") {
			t.Errorf("%s with %s: %s\nwith a made-up one: %s", name, kind, theirs, none)
		}
	}
	tried := 0
	for _, e := range ownerCalls(true) {
		if e.Guard == spec.GuardShared {
			continue
		}
		tried++
		for kind, id := range w.ids {
			same(e.Name, e.Method, e.Path, "{}", kind, id)
		}
	}
	if tried < 40 {
		t.Fatalf("only %d calls tried", tried)
	}
	if after := w.kept(t); after != before {
		t.Errorf("the owner's things changed:\n%s\nwere:\n%s", after, before)
	}
}

// None of Eve's lists names anything of the owner's: that comes with the
// library's own release.
func TestAnInvitedPersonsListsAreTheirOwn(t *testing.T) {
	w := newOwnersArtifact(t)
	for _, e := range ownerCalls(false) {
		got := w.answer(t, e.Method, e.Path, w.eveToken)
		for kind, id := range w.ids {
			if strings.Contains(got, id) {
				t.Errorf("%s names %s of the owner: %s", e.Name, kind, got)
			}
		}
	}
}

// Without opting into originals the old list and open still work. The
// server's owner is the invited one here.
func TestLegacyAgentCannotOpenOriginals(t *testing.T) {
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	ana, anaToken := h.Public(t)
	chi, chiToken := h.Person(t, "chi")
	note, file := h.sharedNote(t, chiToken, "Trip")
	h.place(t, chi, note, ana, librarydomain.RoleEdit, librarydomain.ShareIn)
	var v spec.ThreadView
	h.mustCall(t, "GET", "/api/v1/threads/"+note, anaToken, nil, &v)
	if len(v.Posts) != 1 {
		t.Fatalf("got %d posts, want one", len(v.Posts))
	}
	key, agent := h.Session(t, h.Machine(t, "vm-03"), "s-1")
	// HTTP also checks the key. Resolve must refuse it independently.
	c := library.Caller{Account: ana, SessionID: agent.SessionID}
	if _, err := h.Library.Resolve(t.Context(), c, note, librarydomain.RoleView); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("agent resolving an invitation: %v", err)
	}
	part := library.Part{Kind: library.PartPost, ID: v.Posts[0].ID}
	if _, err := h.Library.ResolvePart(t.Context(), c, part, librarydomain.RoleEdit); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("agent resolving a shared post: %v", err)
	}
	madeUp := kernel.NewID("t")
	tried := 0
	for _, e := range spec.Endpoints {
		if !strings.Contains(e.Path, "{id}") || e.Guard != spec.GuardShared && e.Auth == spec.AuthOwner {
			continue
		}
		path := func(id string) string { return strings.NewReplacer("{id}", id, "{sha256}", file).Replace(e.Path) }
		theirs, none := h.answer(t, e.Method, path(note), key), h.answer(t, e.Method, path(madeUp), key)
		if strings.HasPrefix(theirs, "2") || strings.ReplaceAll(theirs, note, "ID") != strings.ReplaceAll(none, madeUp, "ID") {
			t.Errorf("%s: %s\nof a made-up one: %s", e.Name, theirs, none)
		}
		tried++
	}
	if tried < len(sharedCalls)+5 {
		t.Fatalf("only %d calls tried", tried)
	}
	if got := h.answer(t, "GET", "/api/v1/files/"+file, key); !strings.HasPrefix(got, "404") {
		t.Errorf("the file by its hash: %s", got)
	}
}

// What Eve reads of a page: every version, question and answer, and nothing
// of the account behind it.
func TestAnInvitedPersonReadsTheArtifactAndNotTheAccount(t *testing.T) {
	w := newOwnersArtifact(t)
	private, err := w.Library.Upload(t.Context(), w.owner, library.UploadArtifactInput{Title: "Private", Files: []media.FileRef{w.Upload("p.png", media.TypePNG, []byte("private"))}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Library.Answer(t.Context(), w.owner, w.question, library.AnswerInput{Text: "yes", Artifacts: []string{private.ArtifactID, w.note}}); err != nil {
		t.Fatal(err)
	}
	raw := w.answer(t, "GET", "/api/v1/threads/"+w.page, w.eveToken)
	for what, secret := range map[string]string{"the session": w.ids["the session"], "the machine": w.ids["the machine"], "the machine's name": "vm-03",
		"an artifact Eve can't open": private.ArtifactID, "the owner's email": "ana@example.com"} {
		if strings.Contains(raw, secret) {
			t.Errorf("Eve reads %s: %s", what, raw)
		}
	}
	for _, shown := range []string{"Ship it?", `"text":"yes"`, `"text":"nice"`, w.file, w.note, "claude"} {
		if !strings.Contains(raw, shown) {
			t.Errorf("Eve doesn't read %q: %s", shown, raw)
		}
	}
	note := w.answer(t, "GET", "/api/v1/threads/"+w.note, w.eveToken) + w.answer(t, "GET", "/api/v1/artifacts/"+w.note+"/note", w.eveToken)
	if strings.Contains(note, "not for Eve") || strings.Contains(note, w.ids["the draft"]) || !strings.Contains(note, "the first version") {
		t.Errorf("the note, whose draft is the owner's: %s", note)
	}
	var v spec.ThreadView
	w.mustCall(t, "GET", "/api/v1/threads/"+w.note, w.ownerToken, nil, &v)
	if len(v.Posts) != 1 || v.Draft == nil {
		t.Errorf("reading it kept the draft as a version: %+v", v)
	}
	if got := w.answer(t, "GET", "/api/v1/artifacts/"+w.page+"/note", w.eveToken); !strings.HasPrefix(got, "404") {
		t.Errorf("an agent's page as a note: %s", got)
	}
}

// Eve gets the files the artifact shows, by its own call only, and no other
// file of the owner's, also not one of a reply that was taken back.
func TestAnInvitedPersonsFiles(t *testing.T) {
	w := newOwnersArtifact(t)
	other := w.Upload("other.png", media.TypePNG, []byte("other"))
	if _, err := w.Library.Upload(t.Context(), w.owner, library.UploadArtifactInput{Files: []media.FileRef{other}}); err != nil {
		t.Fatal(err)
	}
	replied := w.Upload("replied.png", media.TypePNG, []byte("replied"))
	rep, err := w.Library.AddReply(t.Context(), w.owner, library.ReplyInput{PostID: w.post, Kind: spec.ReplyNote, Text: "see", Files: []media.FileRef{replied}})
	if err != nil {
		t.Fatal(err)
	}
	drafted := w.Upload("drafted.png", media.TypePNG, []byte("drafted"))
	w.mustCall(t, "POST", "/api/v1/drafts", w.ownerToken, spec.DraftInput{ArtifactID: w.note, Title: "Trip", Body: "x", Files: []media.FileRef{drafted}}, nil)
	get := func(id, sum string, want int) {
		t.Helper()
		if got := w.answer(t, "GET", "/api/v1/artifacts/"+id+"/files/"+sum, w.eveToken); !strings.HasPrefix(got, fmt.Sprint(want)) {
			t.Errorf("%s of %s: %s, want %d", sum, id, got, want)
		}
	}
	get(w.page, w.file, http.StatusOK)
	get(w.page, replied.SHA256, http.StatusOK)
	get(w.page, other.SHA256, http.StatusNotFound)
	get(w.note, w.file, http.StatusNotFound)
	get(w.note, drafted.SHA256, http.StatusNotFound)
	get(w.page, "nonsense", http.StatusNotFound)
	if got := w.answer(t, "GET", "/api/v1/files/"+w.file, w.eveToken); !strings.HasPrefix(got, "404") {
		t.Errorf("by its hash alone: %s", got)
	}
	if err := w.Library.TakeBack(t.Context(), w.owner, rep.ReplyID); err != nil {
		t.Fatal(err)
	}
	get(w.page, replied.SHA256, http.StatusNotFound)
}

// The star and the read mark of Eve are hers: neither moves the owner's.
func TestAnInvitedPersonsMarksAreTheirOwn(t *testing.T) {
	w := newOwnersArtifact(t)
	unread := func(token string) bool {
		var v spec.ThreadView
		w.mustCall(t, "GET", "/api/v1/threads/"+w.page, token, nil, &v)
		return v.Thread.Unread
	}
	owners := unread(w.ownerToken)
	if !unread(w.eveToken) {
		t.Fatal("new to Eve, and not unread")
	}
	w.Clock.Advance(time.Minute)
	w.mustCall(t, "POST", "/api/v1/threads/"+w.page+"/read", w.eveToken, nil, nil)
	if unread(w.eveToken) || unread(w.ownerToken) != owners {
		t.Error("Eve read it: read for her, as it was for the owner")
	}
	w.Clock.Advance(time.Minute)
	if _, err := w.Library.AddReply(t.Context(), w.owner, library.ReplyInput{PostID: w.post, Kind: spec.ReplyNote, Text: "and this"}); err != nil {
		t.Fatal(err)
	}
	if !unread(w.eveToken) {
		t.Error("the owner commented after Eve read it, and it is still read for her")
	}
	w.Clock.Advance(time.Minute)
	before := w.answer(t, "GET", "/api/v1/library", w.ownerToken)
	w.mustCall(t, "POST", "/api/v1/threads/"+w.page+"/read", w.eveToken, nil, nil)
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/star", w.eveToken, nil, nil)
	if got := w.answer(t, "GET", "/api/v1/library", w.ownerToken); got != before {
		t.Errorf("the owner's library after Eve's star: %s\nwas %s", got, before)
	}
	x, err := w.Library.Resolve(t.Context(), library.Caller{Account: w.eve}, w.page, librarydomain.RoleView)
	if err != nil {
		t.Fatal(err)
	}
	starred := func() bool {
		m, err := w.Store.Library().MemberMarks(context.Background(), x)
		if err != nil {
			t.Fatal(err)
		}
		return !m.StarredAt.IsZero()
	}
	if !starred() {
		t.Error("Eve's star is not kept")
	}
	w.mustCall(t, "DELETE", "/api/v1/artifacts/"+w.page+"/star", w.eveToken, nil, nil)
	if starred() || unread(w.eveToken) {
		t.Error("taking the star away: it stays, or the artifact is unread again")
	}
}

// What the owner reads is told to the owner's devices and to nobody else who
// can open the artifact; what Eve reads is not told to the owner.
func TestReadingIsToldToNobodyElse(t *testing.T) {
	w := newOwnersArtifact(t)
	reads := func(token string) int {
		t.Helper()
		return strings.Count(w.answer(t, "GET", "/api/v1/events", token), `"kind":"device.changed","ref":"`+w.page+`"`)
	}
	w.mustCall(t, "POST", "/api/v1/threads/"+w.page+"/read", w.eveToken, nil, nil)
	if n := reads(w.ownerToken); n != 0 {
		t.Fatalf("Eve read it: told %d times to the owner, want none", n)
	}
	w.mustCall(t, "POST", "/api/v1/threads/"+w.page+"/read", w.ownerToken, nil, nil)
	if eve, owner := reads(w.eveToken), reads(w.ownerToken); eve != 0 || owner != 1 {
		t.Errorf("the owner read it: told %d times to Eve and %d to the owner, want 0 and 1", eve, owner)
	}
}

// Who can see it: the owner sees who was invited and how, never that somebody
// declined or that an email has an account; Eve sees who is in.
func TestWhoCanSeeAnArtifact(t *testing.T) {
	w := newOwnersArtifact(t)
	created := testkit.Start
	save := func(handle, state, by string, ends time.Time) {
		who, _ := w.Person(t, handle)
		created = created.Add(time.Minute)
		if err := w.Store.Sharing().SaveSharePerson(t.Context(), sharing.SharePerson{Owner: w.owner, ArtifactID: w.page, Person: who, Role: spec.RoleView,
			State: state, CameBy: by, SentToSealed: "sealed", EndsAt: ends, CreatedAt: created}); err != nil {
			t.Fatal(err)
		}
	}
	save("invited", librarydomain.ShareInvited, sharing.CameByHandle, time.Time{})
	save("declined", librarydomain.ShareDeclined, sharing.CameByHandle, time.Time{})
	save("mailed", librarydomain.ShareInvited, sharing.CameByEmail, time.Time{})
	save("late", librarydomain.ShareInvited, sharing.CameByHandle, testkit.Start.Add(-time.Hour))
	save("removed", librarydomain.ShareRemoved, sharing.CameByHandle, time.Time{})
	save("left", librarydomain.ShareLeft, sharing.CameByHandle, time.Time{})

	read := func(token string) (spec.ArtifactSharing, []string) {
		var out spec.ArtifactSharing
		w.mustCall(t, "GET", "/api/v1/artifacts/"+w.page+"/sharing", token, nil, &out)
		var people []string
		for _, p := range out.People {
			name := "somebody"
			if p.Person != nil {
				name = p.Person.Handle
			}
			people = append(people, name+" "+p.Role+" "+p.State+" "+p.CameBy)
		}
		return out, people
	}
	out, people := read(w.ownerToken)
	same(t, "the owner sees", people, []string{"eve edit in handle", "invited view invited handle", "declined view invited handle", "somebody view invited email"})
	same(t, "the owner's role and copies", []any{out.Role, out.Owner.Handle, len(out.Copies)}, []any{spec.RoleOwner, "ana", 1})
	out, people = read(w.eveToken)
	same(t, "Eve sees", people, []string{"eve edit in "})
	same(t, "Eve's role and the copies", []any{out.Role, out.Owner.Handle, len(out.Copies)}, []any{spec.RoleEdit, "ana", 0})
	if raw := w.answer(t, "GET", "/api/v1/artifacts/"+w.page+"/sharing", w.ownerToken); strings.Contains(raw, "sealed") || strings.Contains(raw, "mailed") {
		t.Errorf("the answer holds an address: %s", raw)
	}
}

// The trace over HTTP: in pages, for its owner; it holds no word of anybody.
func TestTheTraceOverHTTP(t *testing.T) {
	w := newOwnersArtifact(t)
	var all, first, rest spec.Trace
	path := "/api/v1/artifacts/" + w.page + "/trace"
	w.mustCall(t, "GET", path, w.ownerToken, nil, &all)
	var did []string
	for _, l := range all.Lines {
		did = append(did, l.ByKind+" "+l.Action)
		if l.Person == nil || l.Person.Handle != "ana" || l.At == 0 || l.ByKind == "agent" && l.Agent == "" {
			t.Errorf("a line that doesn't say who or when: %+v", l)
		}
	}
	same(t, "newest first", did, []string{"person copy_sent", "person commented", "agent asked", "agent version"})
	w.mustCall(t, "GET", path+"?limit=3", w.ownerToken, nil, &first)
	w.mustCall(t, "GET", fmt.Sprintf("%s?before=%d", path, first.Next), w.ownerToken, nil, &rest)
	same(t, "in two pages", append(first.Lines, rest.Lines...), all.Lines)
	if first.Next == 0 || rest.Next != 0 || all.Next != 0 {
		t.Errorf("next: %d, then %d; whole %d", first.Next, rest.Next, all.Next)
	}
	raw := withoutIDs(w.answer(t, "GET", path, w.ownerToken))
	for _, word := range []string{"nice", "Ship it", "Plan", "example.com", "bao"} {
		if strings.Contains(raw, word) {
			t.Errorf("the trace holds %q: %s", word, raw)
		}
	}
	if got := w.answer(t, "GET", path+"?limit=many", w.ownerToken); !strings.HasPrefix(got, "400") {
		t.Errorf("a limit that is no number: %s", got)
	}
}

// wholeID is a JSON string that is an id as kernel.NewID makes it, and nothing else.
var wholeID = regexp.MustCompile(`"[a-z]+_[a-z2-7]{26}"`)

// withoutIDs is a JSON answer without its ids: their random letters can spell
// a short word, such as somebody's handle, that the answer doesn't say.
func withoutIDs(answer string) string { return wholeID.ReplaceAllString(answer, `""`) }

func TestAWordIsLookedForOutsideOfIDs(t *testing.T) {
	id := kernel.NewID("r")
	id = id[:9] + "bao" + id[12:]
	if got := withoutIDs(`{"subject_id":"` + id + `"}`); strings.Contains(got, "bao") {
		t.Errorf("a random id counts as a word: %s", got)
	}
	for _, says := range []string{`{"handle":"bao"}`, `{"agent":"bao's Claude"}`, `{"to":"r_bao"}`, `{"text":"see ` + id + `"}`} {
		if got := withoutIDs(says); got != says {
			t.Errorf("%s became %s", says, got)
		}
	}
}

// No list or search of an account says the title of an artifact that is closed
// to it, whatever closed it, nor of one it is only invited to.
func TestAClosedArtifactShowsNoTitleInAnyList(t *testing.T) {
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	titles := regexp.MustCompile(`"(Trip|Taken down|Deleted|Of a suspended owner)`)
	for _, who := range standings(t, h) {
		seen := 0
		for _, list := range []string{"shared?what=copy,page,original", "library?originals=true", "library?originals=true&q=trip", "threads"} {
			got := h.answer(t, "GET", "/api/v1/"+list, who.token)
			if !strings.HasPrefix(got, "200") {
				t.Fatalf("%s by %s: %s", list, who.name, got)
			}
			if titles.MatchString(got) {
				seen++
			}
			if who.role == "" && titles.MatchString(got) {
				t.Errorf("%s by %s says a title: %s", list, who.name, got)
			}
		}
		// The lists asked are the ones an open artifact is in.
		if who.role != "" && seen < 2 {
			t.Errorf("%s sees a title in %d lists", who.name, seen)
		}
	}
}
