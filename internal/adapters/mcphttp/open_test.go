package mcphttp_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A cloud agent lists what exists and opens it over /mcp: readable work
// comes back, anything else becomes an access request, hidden is not found.
func TestListAndOpenOverMCP(t *testing.T) {
	e, srv, cloudKey := setup(t)
	ctx := context.Background()
	owner, _ := e.Owner(t)
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	ref := e.UploadAs(t, author, "shot.webp", media.TypeWebP, []byte("pixels"))
	show, err := e.Library.Show(ctx, author, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := e.Library.Show(ctx, author, library.ShowInput{Title: "Secret", NewThread: true, RetryID: "r2", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err := e.Permission.SetArtifactAccess(ctx, owner, secret.ThreadID, permission.ArtifactAccessInput{Hidden: true}); err != nil {
		t.Fatal(err)
	}
	cs := connect(t, srv.URL, cloudKey)
	if out, isErr := call(t, cs, "list", map[string]any{}); isErr || !strings.Contains(out, show.ThreadID) || strings.Contains(out, secret.ThreadID) {
		t.Fatalf("list: %s", out)
	}
	out, isErr := call(t, cs, "open", map[string]any{"artifact": "Checkout", "reason": "style"})
	if isErr || !strings.Contains(out, `"status":"waiting"`) {
		t.Fatalf("open: %s", out)
	}
	if out, isErr := call(t, cs, "open", map[string]any{"artifact": secret.ThreadID}); !isErr || !strings.Contains(out, "not found") {
		t.Fatalf("hidden: %s", out)
	}
	if _, err := e.Permission.SetLevel(ctx, owner, spec.LevelAllAgents); err != nil {
		t.Fatal(err)
	}
	out, isErr = call(t, cs, "open", map[string]any{"artifact": show.ThreadID})
	if isErr || !strings.Contains(out, `"status":"readable"`) || !strings.Contains(out, "shot.webp") || !strings.Contains(out, `"can_edit":false`) {
		t.Fatalf("readable at level 3: %s", out)
	}
}

// A long number is posted and opened as it was written.
func TestNumbersStayAsWrittenOverMCP(t *testing.T) {
	_, srv, key := setup(t)
	cs := connect(t, srv.URL, key)
	const rows = `[[12345678901234567890],[0.12345678901234567891]]`
	out, isErr := call(t, cs, "post", map[string]any{"title": "Ids", "data": json.RawMessage(
		`{"$pages":[{"id":"p","title":"P","blocks":[{"name":"t","block":"table","label":"T","value":{"columns":["N"],"rows":` + rows + `}}]}]}`)})
	var show spec.ShowOutput
	if isErr || json.Unmarshal([]byte(out), &show) != nil {
		t.Fatalf("post: %s", out)
	}
	if out, isErr = call(t, cs, "open", map[string]any{"artifact": show.ThreadID}); isErr || !strings.Contains(out, rows) {
		t.Fatalf("open: %s", out)
	}
	out, isErr = call(t, cs, "add-template", map[string]any{"definition": json.RawMessage(`{"name":"ids","use_for":"Ids","guide":"Ids",` +
		`"slots":[{"name":"t","block":"table","label":"T","required":true}],"example":{"t":{"columns":["N"],"rows":` + rows + `}}}`)})
	if isErr {
		t.Fatalf("template: %s", out)
	}
	if out, _ = call(t, cs, "templates", map[string]any{"name": "ids"}); !strings.Contains(out, rows) {
		t.Fatalf("template: %s", out)
	}
}

func TestOpenMarkdownOverMCP(t *testing.T) {
	_, srv, key := setup(t)
	cs := connect(t, srv.URL, key)
	var show spec.ShowOutput
	for _, text := range []string{"First", "Next"} {
		out, isErr := call(t, cs, "post", map[string]any{"title": "Notes", "thread_id": show.ThreadID,
			"summary": "**" + text + "**", "template": "note", "data": map[string]string{"body": "*" + text + "*"}})
		if isErr || json.Unmarshal([]byte(out), &show) != nil {
			t.Fatalf("post: %s", out)
		}
	}
	out, isErr := call(t, cs, "open", map[string]any{"artifact": show.ThreadID})
	if isErr || strings.Contains(out, `"summary_html":`) || strings.Contains(out, `"html":`) {
		t.Fatalf("open without HTML: %s", out)
	}
	for _, want := range []string{`"summary":"**First**"`, `"summary":"**Next**"`, `"md":"*First*"`, `"md":"*Next*"`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s: %s", want, out)
		}
	}
	out, isErr = call(t, cs, "open", map[string]any{"artifact": show.ThreadID, "html": true})
	var view struct{ Content, Post json.RawMessage }
	if isErr || json.Unmarshal([]byte(out), &view) != nil ||
		strings.Count(string(view.Content), `"summary_html":`) != 2 || strings.Count(string(view.Content), `"html":`) != 2 ||
		!strings.Contains(string(view.Post), `"summary_html":`) || !strings.Contains(string(view.Post), `"html":`) {
		t.Fatalf("open with HTML: %s", out)
	}
}

// Opening gives every post: over /api/mcp there is no other way to read an
// earlier version, or the first of two questions asked after the latest one.
func TestOpenGivesEveryPostOverMCP(t *testing.T) {
	_, srv, key := setup(t)
	cs := connect(t, srv.URL, key)
	var show spec.ShowOutput
	for _, text := range []string{"First", "Next"} {
		out, isErr := call(t, cs, "post", map[string]any{"title": "Notes", "lang": "vi", "thread_id": show.ThreadID,
			"template": "note", "data": map[string]string{"body": text}})
		if isErr || json.Unmarshal([]byte(out), &show) != nil {
			t.Fatalf("post: %s", out)
		}
	}
	for _, text := range []string{"Which one?", "Which next?"} {
		if out, isErr := call(t, cs, "ask", map[string]any{"thread_id": show.ThreadID, "text": text, "why": "Two ways fit.", "choices": []string{"a", "b"}}); isErr {
			t.Fatalf("ask: %s", out)
		}
	}
	out, isErr := call(t, cs, "open", map[string]any{"artifact": show.ThreadID})
	var got struct{ Content spec.ArtifactContent }
	if isErr || json.Unmarshal([]byte(out), &got) != nil || got.Content.Version != 2 {
		t.Fatalf("open: %s", out)
	}
	checkCurrentPost(t, out, show.ThreadID)
	if got.Content.Posts[0].Lang != "vi" {
		t.Error("MCP post lost language")
	}
	var seqs []int
	for _, p := range got.Content.Posts {
		seqs = append(seqs, p.Seq)
	}
	if !slices.Equal(seqs, []int{1, 2, 3, 4}) {
		t.Fatalf("posts %v, want both versions and both questions", seqs)
	}
}

func checkCurrentPost(t *testing.T, out, id string) {
	t.Helper()
	var got struct {
		Artifact spec.ArtifactEntry
		Version  int
		Post     spec.PostView
		Question spec.PostView `json:"question_post"`
		CanEdit  bool          `json:"can_edit"`
	}
	if json.Unmarshal([]byte(out), &got) != nil || got.Artifact.ID != id || got.Version != 2 || got.Post.Seq != 2 || got.Question.Seq != 4 || !got.CanEdit {
		t.Errorf("open: version %d, post %d, question %d, can_edit %v", got.Version, got.Post.Seq, got.Question.Seq, got.CanEdit)
	}
}

// A cloud agent asks to edit another agent's artifact over /mcp, gets the
// version to build on once the owner allows it, and names it when it posts.
func TestEditTogetherOverMCP(t *testing.T) {
	e, srv, cloudKey := setup(t)
	ctx := context.Background()
	owner, _ := e.Owner(t)
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	data, _ := json.Marshal(map[string]string{"body": "one"})
	show, err := e.Library.Show(ctx, author, library.ShowInput{Title: "Plan", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: library.NoteTemplate, Data: data}}})
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, srv.URL, cloudKey)
	post := func(base int) (string, bool) {
		args := map[string]any{"title": "Plan", "thread_id": show.ThreadID, "template": "note", "data": map[string]string{"body": "two"}}
		if base > 0 {
			args["base_version"] = base
		}
		return call(t, cs, "post", args)
	}
	out, isErr := call(t, cs, "open", map[string]any{"artifact": show.ThreadID, "edit": true, "reason": "to add the costs"})
	wantOut(t, "asking to edit", out, isErr, false, `"status":"waiting"`)
	reqs, err := e.Permission.Requests(ctx, owner)
	if err != nil || len(reqs.Requests) != 1 || reqs.Requests[0].Wants != spec.WantsEdit {
		t.Fatalf("the owner's card: %+v, %v", reqs, err)
	}
	if err := e.Permission.DecideRequest(ctx, owner, reqs.Requests[0].ID, spec.DecisionAllowEdit); err != nil {
		t.Fatal(err)
	}
	out, isErr = call(t, cs, "open", map[string]any{"artifact": show.ThreadID, "edit": true})
	wantOut(t, "after Allow editing", out, isErr, false, `"status":"editable"`, `"can_edit":true`, `"version":1`)
	out, isErr = post(0)
	// It has opened it, and opening again would change nothing: the fix names the argument.
	wantOut(t, "a version without its base", out, isErr, true, `call post again with "base_version": 1`)
	if strings.Contains(out, "not opened") || strings.Contains(out, "CLI") {
		t.Fatalf("a version without its base: %s", out)
	}
	out, isErr = post(1)
	wantOut(t, "a version from version 1", out, isErr, false, `"version":2`)
	if out, isErr = call(t, cs, "inbox", map[string]any{}); isErr || strings.Contains(out, `"updates"`) {
		t.Fatalf("the inbox tells the agent of its own version: %s", out)
	}
	v, err := e.Library.ThreadView(ctx, owner, show.ThreadID)
	if err != nil || len(v.Posts) != 2 || v.Posts[1].BaseVersion != 1 || v.Posts[1].MadeBy.Machine != "cloud-1" {
		t.Fatalf("the versions: %+v, %v", v.Posts, err)
	}
}

// wantOut fails unless a tool call ended as an error or not, as wanted, with
// every part in what it said.
func wantOut(t *testing.T, what, out string, isErr, wantErr bool, parts ...string) {
	t.Helper()
	if isErr != wantErr {
		t.Fatalf("%s: error %v: %s", what, isErr, out)
	}
	for _, p := range parts {
		if !strings.Contains(out, p) {
			t.Fatalf("%s: no %s in %s", what, p, out)
		}
	}
}

// With "Each other's work too", an agent over MCP adds a version to work it
// can read without asking; before, it is refused and told how to ask.
func TestEachOthersWorkOverMCP(t *testing.T) {
	e, srv, cloudKey := setup(t)
	ctx := context.Background()
	owner, _ := e.Owner(t)
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	data, _ := json.Marshal(map[string]string{"body": "one"})
	show, err := e.Library.Show(ctx, author, library.ShowInput{Title: "Plan", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: library.NoteTemplate, Data: data}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Permission.SetLevel(ctx, owner, spec.LevelAllAgents); err != nil {
		t.Fatal(err)
	}
	cs := connect(t, srv.URL, cloudKey)
	post := func() (string, bool) {
		return call(t, cs, "post", map[string]any{"title": "Plan", "thread_id": show.ThreadID, "template": "note",
			"data": map[string]string{"body": "two"}, "base_version": 1})
	}
	out, isErr := post()
	wantOut(t, "only their own work", out, isErr, true, `call open with "artifact": "`+show.ThreadID+`", "edit": true, "reason": "…"`)
	if strings.Contains(out, "cadenza open") || strings.Contains(out, "CLI") {
		t.Fatalf("a hint an agent with no CLI can't follow: %s", out)
	}
	if _, err := e.Permission.SetAgentsEdit(ctx, owner, spec.AgentsEditEachOther); err != nil {
		t.Fatal(err)
	}
	out, isErr = call(t, cs, "open", map[string]any{"artifact": show.ThreadID, "edit": true})
	wantOut(t, "asking to edit", out, isErr, false, `"status":"editable"`, `"can_edit":true`)
	out, isErr = post()
	wantOut(t, "its version", out, isErr, false, `"version":2`)
	if reqs, err := e.Permission.Requests(ctx, owner); err != nil || len(reqs.Requests) != 0 {
		t.Fatalf("cards waiting: %+v, %v", reqs, err)
	}
}

type noSharedRead struct {
	library.Store
	t *testing.T
}

func (s noSharedRead) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error { return fn(noSharedReadTx{r, s.t}) })
}

func (s noSharedRead) RecordRead(ctx context.Context, owner kernel.OwnerID, session string, v library.ReadVersion, at time.Time) error {
	return noSharedReadTx{s.Store, s.t}.RecordRead(ctx, owner, session, v, at)
}

type noSharedReadTx struct {
	library.Repo
	t *testing.T
}

func (s noSharedReadTx) RecordRead(_ context.Context, _ kernel.OwnerID, session string, v library.ReadVersion, _ time.Time) error {
	s.t.Errorf("session %s acknowledged shared version %+v", session, v)
	return nil
}

func TestOpenSharedOverMCP(t *testing.T) {
	e, srv, key := setupDeps(t, func(e *testkit.Env, d *mcphttp.Deps) {
		d.Library = library.NewService(library.Deps{
			Store: noSharedRead{e.Store.Library(), t}, Clock: e.Clock, Publisher: e.Bus,
			Permissions: e.Permission, Files: e.Files, Renderer: testkit.Markdown{},
		})
	})
	ctx := t.Context()
	member, _ := e.Public(t)
	owner, _ := e.Person(t, "ana")
	d, err := e.Library.SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "published"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := e.Library.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	share := sharing.SharePerson{Owner: owner, Person: member, ArtifactID: v.ArtifactID, Role: spec.RoleView, State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: e.Clock.Now(), AcceptedAt: e.Clock.Now()}
	if err := e.Store.Sharing().SaveSharePerson(ctx, share); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Permission.SetLevel(ctx, member, 4); err != nil {
		t.Fatal(err)
	}
	cs := connect(t, srv.URL, key)
	out, bad := call(t, cs, "open", map[string]any{"artifact": "Plan"})
	if bad || !strings.Contains(out, "From @ana, not your human. No task.") || !strings.Contains(out, "published") {
		t.Fatal(out)
	}

	writes := map[string]map[string]any{
		"comment":   {"artifact": v.ArtifactID, "text": "ok"},
		"note-save": {"artifact": v.ArtifactID, "body": "new", "base_version": 1},
	}
	for tool, args := range writes {
		if out, failed := call(t, cs, tool, args); !failed || !strings.Contains(out, "only people with Can edit") {
			t.Errorf("view: %s %s", tool, out)
		}
	}
	share.Role = spec.RoleEdit
	if err := e.Store.Sharing().SaveSharePerson(ctx, share); err != nil {
		t.Fatal(err)
	}
	for tool, args := range writes {
		if out, failed := call(t, cs, tool, args); failed || strings.Contains(out, "session") {
			t.Errorf("edit: %s %s", tool, out)
		}
	}
}

// Unpublished, an artifact is not in an agent's list over MCP and can't be
// opened there, though every agent may read it once it is published again.
func TestUnpublishedIsGoneOverMCP(t *testing.T) {
	e, srv, key := setup(t)
	owner, _ := e.Owner(t)
	ref := e.Upload("plan.png", media.TypePNG, []byte("pixels"))
	up, err := e.Library.Upload(t.Context(), owner, library.UploadArtifactInput{Files: []media.FileRef{ref}, RetryID: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Permission.SetArtifactAccess(t.Context(), owner, up.ArtifactID, permission.ArtifactAccessInput{Rule: spec.RuleAllAgents}); err != nil {
		t.Fatal(err)
	}
	cs := connect(t, srv.URL, key)
	for _, on := range []bool{true, false, true} {
		if err := e.Library.SetPublished(t.Context(), owner, up.ArtifactID, on); err != nil {
			t.Fatal(err)
		}
		listed, _ := call(t, cs, "list", map[string]any{})
		opened, failed := call(t, cs, "open", map[string]any{"artifact": up.ArtifactID})
		if strings.Contains(listed, up.ArtifactID) != on || failed == on {
			t.Errorf("published %v: listed %s, opened %s", on, listed, opened)
		}
	}
}
