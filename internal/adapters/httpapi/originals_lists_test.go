package httpapi_test

import (
	"cmp"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const (
	libraryWithOriginals = "/api/v1/library?originals=true&archived=true"
	sharedWithOriginals  = "/api/v1/shared?what=original"
)

// Everybody the calls for one artifact can meet, and their lists: a list
// names the artifact to exactly those it opens to, and only when they ask.
func TestTheListsNameWhatOpens(t *testing.T) {
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	for _, who := range standings(t, h) {
		opens := strings.HasPrefix(h.answer(t, "GET", "/api/v1/threads/"+who.id, who.token), "200")
		if opens != (who.role != "") {
			t.Fatalf("%s: opens %v", who.name, opens)
		}
		named := func(path string) bool { return strings.Contains(h.answer(t, "GET", path, who.token), who.id) }
		if got := named(libraryWithOriginals); got != opens {
			t.Errorf("%s: in the library %v, opens %v", who.name, got, opens)
		}
		own := who.role == librarydomain.RoleOwner
		invited := who.name == librarydomain.ShareInvited
		if got := named(sharedWithOriginals); got != (opens && !own || invited) {
			t.Errorf("%s: in Shared with you %v, opens %v", who.name, got, opens)
		}
		for _, path := range []string{"/api/v1/library?archived=true", "/api/v1/shared", "/api/v1/shared?pages=true", "/api/v1/shared?what=copy,page"} {
			if named(path) && (!own || !strings.Contains(path, "library")) {
				t.Errorf("%s: %s names it, and nobody asked for other people's artifacts", who.name, path)
			}
		}
	}
}

// originalRowGets and originalRowNever decide about every field of a row about
// somebody else's artifact, like memberGets and memberNever for one artifact.
var originalRowGets = map[string]string{
	"library items": "id title status agent posts open_questions unread updated_at kind summary author starred needs_you role from groups found " +
		"question_only question_posts template template_title files canvas_version thumb_url wants_ok asked_by",
	"library items.from":   "id handle name",
	"library items.groups": "client author",
	"library items.found":  "in post page page_title",
	"library items.files":  "count ext type size meta",
	"shared items":         "id what from state kind role title created_at updated_at",
	"shared items.from":    "id handle name server looks_like was was_until used_before used_before_until",
}

var originalRowNever = map[string]string{
	"library items": "machine machine_id session_id client_id client_name repo shared_url unpublished access public public_until published_by wants_read wants_publish review_mentions archived_by shared_with invited links sent",
	"shared items":  "version link link_role", // an artifact is always the newest, and opens by its id; link_role is an answer about a link
}

func TestEveryFieldOfARowAboutAnOriginalIsDecided(t *testing.T) {
	names := func(v any) map[string]bool {
		out := map[string]bool{}
		for name := range jsonFields(reflect.TypeOf(v)) {
			out[name] = true
		}
		return out
	}
	rows := map[string]map[string]bool{
		"library items":        names(spec.LibraryItem{}),
		"library items.from":   names(spec.LibrarySharedBy{}),
		"library items.groups": names(spec.LibraryGroups{}),
		"library items.found":  names(spec.LibraryFound{}),
		"library items.files":  names(spec.LibraryRowFiles{}),
		"shared items":         names(spec.SharedItem{}),
		"shared items.from":    names(spec.Person{}),
	}
	for in, fields := range rows {
		gets, never := strings.Fields(originalRowGets[in]), strings.Fields(originalRowNever[in])
		for name := range fields {
			if slices.Contains(gets, name) == slices.Contains(never, name) {
				t.Errorf("%s: %q has no decision, or two: does an invited person get it?", in, name)
			}
		}
		for _, name := range slices.Concat(gets, never) {
			if !fields[name] {
				t.Errorf("%s: %q is decided about and is no field", in, name)
			}
		}
	}
}

// rowOver is the row about id in the list of an answer, as it was sent.
func rowOver(t *testing.T, answer, id string) map[string]any {
	t.Helper()
	_, body, _ := strings.Cut(answer, "{")
	var out struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal([]byte("{"+body), &out); err != nil {
		t.Fatalf("%v: %s", err, answer)
	}
	for _, it := range out.Items {
		if it["id"] == id {
			return it
		}
	}
	t.Fatalf("no row about %s: %s", id, answer)
	return nil
}

// accountFacts gives the owner's page what a library row says about its
// owner's account: a live public page an agent made, an agent that asks to
// read it, and one that asks to publish it.
func (w *ownersArtifact) accountFacts(t *testing.T) {
	t.Helper()
	ctx, at := t.Context(), w.Clock.Now()
	for _, err := range []error{
		w.Store.Sharing().CreateSent(ctx, &sharingdomain.Sent{ID: "sc_1", Owner: w.owner, ArtifactID: w.page, Audience: sharingdomain.AudiencePublic,
			SentBy: "claude-code", CreatedAt: at, UpdatedAt: at, Page: sharingdomain.Page{EndsAt: at.Add(time.Hour)}}),
		w.Store.Permission().CreateRequest(ctx, &permission.Request{ID: "ar_1", Owner: w.owner, SessionID: w.ids["the session"], ArtifactID: w.page,
			Status: permissiondomain.RequestOpen, CreatedAt: at, ExpiresAt: at.Add(24 * time.Hour)}),
		w.Store.Sharing().CreatePublishRequest(ctx, &sharingdomain.PublishRequest{ID: "pr_1", Owner: w.owner, SessionID: w.ids["the session"], Agent: "codex",
			ArtifactID: w.page, Status: sharingdomain.RequestOpen, CreatedAt: at}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// What a row really tells an invited person: everything decided, and nothing
// of what the owner's own row says about the owner's account.
func TestARowAboutAnOriginalTellsNothingOfTheAccount(t *testing.T) {
	w := newOwnersArtifact(t)
	ctx := t.Context()
	up, err := w.Library.Upload(ctx, w.owner, library.UploadArtifactInput{Title: "Shot", Files: []media.FileRef{w.Upload("s.png", media.TypePNG, []byte("shot"))}})
	if err != nil {
		t.Fatal(err)
	}
	w.place(t, w.owner, up.ArtifactID, w.eve, librarydomain.RoleView, librarydomain.ShareIn)
	w.accountFacts(t)
	check := func(path, in, id string, wants ...string) {
		t.Helper()
		got := w.answer(t, "GET", path, w.eveToken)
		row := rowOver(t, got, id)
		held := map[string]bool{}
		var look func(m map[string]any, in string)
		look = func(m map[string]any, in string) {
			for name, v := range m {
				if zero(v) {
					continue
				}
				held[in+"/"+name] = true
				if !slices.Contains(strings.Fields(originalRowGets[in]), name) {
					t.Errorf("%s: Eve gets %q of %s, which is never theirs: %v", path, name, in, v)
				}
				if sub, ok := v.(map[string]any); ok {
					look(sub, in+"."+name)
				}
			}
		}
		look(row, in)
		for _, name := range wants {
			if !held[in+"/"+name] {
				t.Errorf("%s: Eve's row about %s has no %s: %v", path, id, name, row)
			}
		}
		for what, secret := range map[string]string{"the session": w.ids["the session"], "the machine": w.ids["the machine"], "the machine's name": "vm-0",
			"the draft": "not for Eve", "the owner's email": "ana@example.com"} {
			if strings.Contains(got, secret) {
				t.Errorf("%s: Eve reads %s: %s", path, what, got)
			}
		}
	}
	check(libraryWithOriginals, "library items", w.page, "title", "status", "agent", "open_questions", "unread", "role", "from", "needs_you", "asked_by", "files", "thumb_url")
	check(libraryWithOriginals, "library items", up.ArtifactID, "files", "thumb_url", "kind", "role")
	check(libraryWithOriginals, "library items", w.note, "canvas_version")
	check(libraryWithOriginals+"&q=version", "library items", w.note, "found")
	check(sharedWithOriginals, "shared items", w.page, "title", "role", "kind", "what", "state")
	if err := w.Library.SetThreadStatus(ctx, w.owner, w.page, library.ThreadStatusInput{Status: librarydomain.ThreadArchived}); err != nil {
		t.Fatal(err)
	}
	if err := w.Store.Library().SaveAgentArchive(ctx, w.owner, w.page, library.AgentArchive{Agent: "codex", At: w.Clock.Now()}); err != nil {
		t.Fatal(err)
	}
	check(libraryWithOriginals+"&also=archived", "library items", w.page, "status")
	// The owner's own row has what Eve's must not.
	own := rowOver(t, w.answer(t, "GET", "/api/v1/library?archived=true", w.ownerToken), w.page)
	for _, name := range []string{"machine", "machine_id", "session_id", "access", "public", "public_until", "published_by", "wants_read", "wants_publish", "archived_by"} {
		if zero(own[name]) {
			t.Errorf("the owner's row has no %s, so this proves nothing about it", name)
		}
	}
}

// An invitation tells who, what kind and which role, and not the title nor
// that the artifact changed.
func TestAnInvitationShowsNoTitle(t *testing.T) {
	w := newOwnersArtifact(t)
	bao, baoToken := w.Person(t, "binh")
	w.place(t, w.owner, w.page, bao, librarydomain.RoleEdit, librarydomain.ShareInvited)
	got := w.answer(t, "GET", sharedWithOriginals, baoToken)
	row := rowOver(t, got, w.page)
	if strings.Contains(got, ownerPlan) || row["title"] != nil || row["updated_at"] != row["created_at"] ||
		row["state"] != sharingdomain.ShareRequest || row["role"] != spec.RoleEdit || row["what"] != spec.SharedOriginalItem || row["kind"] == "" {
		t.Errorf("the invitation: %v", row)
	}
}

// received is Eve's Shared with you with the kinds of what, which come last
// received first and then by id.
func (w *ownersArtifact) received(t *testing.T, what string) (ids, kinds []string) {
	t.Helper()
	var out spec.SharedList
	w.mustCall(t, "GET", "/api/v1/shared?what="+what, w.eveToken, nil, &out)
	if !slices.IsSortedFunc(out.Items, func(a, b spec.SharedItem) int {
		return cmp.Or(cmp.Compare(b.CreatedAt, a.CreatedAt), cmp.Compare(b.ID, a.ID))
	}) {
		t.Errorf("%s: out of order: %+v", what, out.Items)
	}
	for _, it := range out.Items {
		ids, kinds = append(ids, it.ID), append(kinds, it.What)
	}
	return ids, kinds
}

// Shared with you as one list: copies and other people's artifacts by when
// they came, whatever the kinds asked for.
func TestSharedWithYouAsOneList(t *testing.T) {
	w := newOwnersArtifact(t)
	came := testkit.Start.Add(time.Hour)
	w.Handle(t, w.eve, "eve")
	for _, id := range []string{w.page, w.note} {
		if _, err := w.Sharing.Send(t.Context(), w.owner, id, sharing.SendInput{To: "@eve"}); err != nil {
			t.Fatal(err)
		}
		w.Clock.Advance(time.Minute)
	}
	late, _ := w.sharedNote(t, w.ownerToken, "Late")
	if err := w.Store.Sharing().SaveSharePerson(t.Context(), sharing.SharePerson{Owner: w.owner, ArtifactID: late, Person: w.eve, Role: spec.RoleView,
		State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: came.Add(24 * time.Hour), AcceptedAt: came}); err != nil {
		t.Fatal(err)
	}
	ids, kinds := w.received(t, "copy,original")
	copies, _ := w.received(t, "copy")
	originals, _ := w.received(t, "original")
	if len(ids) != len(copies)+len(originals) || len(originals) != 3 || len(copies) != 2 || ids[0] != late ||
		kinds[0] != spec.SharedOriginalItem || !slices.Contains(kinds, spec.SharedCopyItem) {
		t.Errorf("one list: %v %v; copies %v, originals %v", ids, kinds, copies, originals)
	}
	if ids, _ := w.received(t, "photo"); len(ids) != 0 {
		t.Errorf("a kind this server doesn't know: %v", ids)
	}
	if ids, _ := w.received(t, "photo,original"); len(ids) != 3 {
		t.Errorf("beside one it does: %v", ids)
	}
	var from spec.SharedList
	w.mustCall(t, "GET", "/api/v1/shared?what=original&from="+string(w.eve), w.eveToken, nil, &from)
	if len(from.Items) != 0 {
		t.Errorf("from somebody else: %+v", from.Items)
	}
}

// library is a page of Eve's library with other people's artifacts, and its
// ids in their own order.
func (w *ownersArtifact) library(t *testing.T, q string) (page spec.LibraryPage, ids []string) {
	t.Helper()
	w.mustCall(t, "GET", "/api/v1/library?originals=1"+q, w.eveToken, nil, &page)
	for _, it := range page.Items {
		ids = append(ids, it.ID)
	}
	slices.Sort(ids)
	return page, ids
}

// Eve's star, read mark and search in her library, and none of it in Ana's.
func TestAnOriginalInTheLibraryOfAnInvitedPerson(t *testing.T) {
	w := newOwnersArtifact(t)
	both := []string{w.page, w.note}
	slices.Sort(both)
	p, ids := w.library(t, "")
	same(t, "her library", ids, both)
	same(t, "its counts", []int{p.Counts.Total, p.Counts.Matching, p.Counts.Starred, p.Counts.NeedsYou}, []int{2, 2, 0, 1})
	if it := p.Items[0]; it.Role != spec.RoleEdit || it.From == nil || it.From.Handle != "ana" || it.Groups.Author != spec.GroupShared || !it.Unread {
		t.Errorf("the row: %+v", it)
	}
	before := w.kept(t)
	w.Clock.Advance(time.Minute)
	w.mustCall(t, "POST", "/api/v1/threads/"+w.page+"/read", w.eveToken, nil, nil)
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/star", w.eveToken, nil, nil)
	p, ids = w.library(t, "&star=1")
	same(t, "starred", ids, []string{w.page})
	if p.Items[0].Unread || !p.Items[0].Starred || p.Counts.Starred != 1 || p.Counts.Matching != 1 {
		t.Errorf("read and starred: %+v %+v", p.Items[0], p.Counts)
	}
	if after := w.kept(t); after != before {
		t.Errorf("the owner's things changed:\n%s\nwere:\n%s", after, before)
	}
	if err := w.Sharing.Block(t.Context(), w.owner, string(w.eve), true); err != nil {
		t.Fatal(err)
	}
	if p, _ := w.library(t, ""); len(p.Items) != 0 || p.Counts.Total != 0 {
		t.Errorf("blocked: %+v", p)
	}
}

// What Eve finds of the owner's artifacts, and that nothing finds them by
// what is the owner's to know; then all of them, a row at a time.
func TestAnInvitedPersonFindsAnOriginal(t *testing.T) {
	w := newOwnersArtifact(t)
	for q, want := range map[string][]string{"&q=first": {w.note}, "&q=claude": {w.page}, "&q=vm-03": nil, "&q=eve": nil,
		"&machine=" + w.ids["the machine"]: nil, "&session=" + w.ids["the session"]: nil, "&who=yours": nil, "&who=agents": nil, "&also=public": nil} {
		_, got := w.library(t, q)
		same(t, q, got, want)
	}
	first, one := w.library(t, "&limit=1")
	last, two := w.library(t, "&limit=1&cursor="+first.Next)
	if len(one) != 1 || len(two) != 1 || one[0] == two[0] || first.Next == "" || last.Next != "" {
		t.Errorf("a row at a time: %v then %v, cursors %q and %q", one, two, first.Next, last.Next)
	}
}
