package httpapi_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Agents editing together over HTTP: the routes, the names in the JSON, and
// what an app or a CLI from before sees.

func addVersion(t *testing.T, h *harness, agent, artifact, retry string, base int) (int, spec.ErrorBody, spec.ShowOutput) {
	t.Helper()
	page := media.FileRef{SHA256: sha("page"), Size: 4, Type: media.TypeHTML, Name: "page.html"}
	var out spec.ShowOutput
	code, e := h.call(t, "POST", "/api/v1/posts", agent, spec.ShowInput{Title: "Fix checkout", ThreadID: artifact, RetryID: retry,
		BaseVersion: base, Attachments: []spec.Attachment{{File: &page}}}, &out)
	return code, e, out
}

// An old app only knows Allow: on a request to edit it gives reading to the
// computer and never editing.
func TestAnOldAppAllowsReadingOnly(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	editor, _ := h.Session(t, h.Machine(t, "vm-04"), "s2")
	var req spec.OpenRequestOutput
	h.mustCall(t, "POST", "/api/v1/artifacts/"+made[0]+"/request", editor, spec.OpenRequestInput{Reason: "to fix it", Edit: true}, &req)
	if req.Status != spec.OpenWaiting || req.Wants != spec.WantsEdit {
		t.Fatalf("asking to edit: %+v", req)
	}
	var cards map[string][]map[string]any
	h.mustCall(t, "GET", "/api/v1/access-requests", owner, nil, &cards)
	if len(cards["requests"]) != 1 || cards["requests"][0]["wants"] != "edit" {
		t.Fatalf("the card: %v", cards)
	}
	if code := decide(t, h, owner, req.RequestID, spec.DecisionAllow); code >= 300 {
		t.Fatalf("allow: %d", code)
	}
	var state spec.OpenRequestOutput
	h.mustCall(t, "GET", "/api/v1/access-requests/"+req.RequestID+"/wait", editor, nil, &state)
	if state.Status != spec.OpenReadable {
		t.Fatalf("the agent hears %+v, want readable", state)
	}
	h.mustCall(t, "GET", "/api/v1/artifacts/"+made[0], editor, nil, nil)
	if code, e, _ := addVersion(t, h, editor, made[0], "mine", 1); code != http.StatusForbidden || !strings.Contains(e.Fix, "--edit") {
		t.Fatalf("its post: %d %+v", code, e)
	}
	var grants spec.GrantList
	h.mustCall(t, "GET", "/api/v1/grants", owner, nil, &grants)
	if len(grants.Grants) != 1 || grants.Grants[0].CanEdit || grants.Grants[0].Scope != spec.ScopeMachine {
		t.Fatalf("grants %+v", grants.Grants)
	}
}

// Allow editing, the switch on the grant, and the names an app reads.
func TestEditingOverHTTP(t *testing.T) {
	h, owner, maker, made := libraryHarness(t)
	art := made[0]
	editor, edActor := h.Session(t, h.Machine(t, "vm-04"), "s2")
	// As the CLI does before a post: the file is the editor's own upload too.
	h.upload(t, editor, media.FileRef{SHA256: sha("page"), Size: 4, Type: media.TypeHTML, Name: "page.html"}, []byte("page"))
	var req spec.OpenRequestOutput
	h.mustCall(t, "POST", "/api/v1/artifacts/"+art+"/request", editor, spec.OpenRequestInput{Edit: true}, &req)
	if code := decide(t, h, owner, req.RequestID, spec.DecisionAllowEdit); code >= 300 {
		t.Fatalf("allow-edit: %d", code)
	}
	var read map[string]any
	h.mustCall(t, "GET", "/api/v1/artifacts/"+art, editor, nil, &read)
	if read["can_edit"] != true || read["version"] != float64(1) {
		t.Fatalf("the editor reads %v", read)
	}
	code, e, out := addVersion(t, h, editor, art, "two", 1)
	if code >= 300 || out.Version != 2 {
		t.Fatalf("the editor's version: %d %+v %+v", code, e, out)
	}
	// An older CLI of the maker names no base: 409 with the artifact's id.
	if code, e, _ := addVersion(t, h, maker, art, "three", 0); code != http.StatusConflict || e.ArtifactID != art {
		t.Fatalf("the maker over an unseen version: %d %+v", code, e)
	}

	grant := ownerSeesTheEditor(t, h, owner, art, edActor.SessionID)
	editSwitchAndRemove(t, h, editing{art: art, grant: grant, version: out.PostID, owner: owner, maker: maker, editor: editor, session: edActor.SessionID})
}

// ownerSeesTheEditor checks who made version 2 and who can edit, as the
// owner's app reads them, and returns the editor's grant.
func ownerSeesTheEditor(t *testing.T, h *harness, owner, art, session string) string {
	t.Helper()
	var view map[string]any
	h.mustCall(t, "GET", "/api/v1/threads/"+art, owner, nil, &view)
	posts := view["posts"].([]any)
	by := posts[1].(map[string]any)["made_by"].(map[string]any)
	if by["kind"] != "agent" || by["session_id"] != session || by["machine"] != "vm-04" || posts[1].(map[string]any)["base_version"] != float64(1) {
		t.Fatalf("version 2 in the owner's view: %v", posts[1])
	}

	var access map[string]any
	h.mustCall(t, "GET", "/api/v1/artifacts/"+art+"/access", owner, nil, &access)
	editors, _ := json.Marshal(access["editors"])
	var who []spec.Editor
	_ = json.Unmarshal(editors, &who)
	if len(who) != 2 || who[0].By != spec.EditorMaker || who[1].By != spec.EditorGrant || who[1].SessionID != session ||
		access["maker"].(map[string]any)["machine"] != "vm-03" {
		t.Fatalf("who can edit: %s", editors)
	}
	grants := access["grants"].([]any)
	grant := grants[0].(map[string]any)
	if len(grants) != 1 || grant["can_edit"] != true {
		t.Fatalf("grants: %v", grants)
	}
	return grant["id"].(string)
}

// editing is one artifact with an agent that was allowed to edit it.
type editing struct {
	art, grant, version  string // version is the post the editor added
	owner, maker, editor string // keys
	session              string // the editor's
}

// editSwitchAndRemove turns editing off and on, then removes the access.
func editSwitchAndRemove(t *testing.T, h *harness, x editing) {
	t.Helper()
	art, owner, maker, editor := x.art, x.owner, x.maker, x.editor
	id := x.grant
	var access map[string]any
	// Can view, then Can edit again.
	edit := "/api/v1/grants/" + id + "/edit"
	h.mustCall(t, "POST", edit, owner, spec.GrantEditInput{}, nil)
	if code, _, _ := addVersion(t, h, editor, art, "four", 2); code != http.StatusForbidden {
		t.Fatalf("a post after Can view: %d", code)
	}
	h.mustCall(t, "GET", "/api/v1/artifacts/"+art, editor, nil, nil)
	h.mustCall(t, "POST", edit, owner, spec.GrantEditInput{CanEdit: true}, nil)
	if code, e, _ := addVersion(t, h, editor, art, "four", 2); code >= 300 {
		t.Fatalf("a post after Can edit: %d %+v", code, e)
	}
	if code, _ := h.call(t, "POST", "/api/v1/grants/g_none/edit", owner, spec.GrantEditInput{CanEdit: true}, nil); code != http.StatusNotFound {
		t.Fatalf("no such grant: %d", code)
	}
	for name, key := range map[string]string{"the editor": editor, "the maker": maker} {
		if code, _ := h.call(t, "POST", edit, key, spec.GrantEditInput{CanEdit: true}, nil); code < 400 {
			t.Fatalf("%s changed a grant: %d", name, code)
		}
	}

	// Removed: the next post is refused, and a comment for it is not sent.
	h.mustCall(t, "DELETE", "/api/v1/grants/"+id, owner, nil, nil)
	if code, e, _ := addVersion(t, h, editor, art, "five", 3); code != http.StatusForbidden {
		t.Fatalf("a post after Remove: %d %+v", code, e)
	}
	note := spec.ReplyInput{PostID: x.version, Kind: spec.ReplyNote, Text: "see"}
	if code, e := h.call(t, "POST", "/api/v1/replies", owner, note, nil); code != http.StatusConflict || e.ArtifactID != art {
		t.Fatalf("a comment for a removed editor: %d %+v", code, e)
	}
	note.SessionID = x.session
	if code, _ := h.call(t, "POST", "/api/v1/replies", owner, note, nil); code != http.StatusBadRequest {
		t.Fatalf("naming a session that can't edit: %d", code)
	}
	var sent map[string]any
	h.mustCall(t, "GET", "/api/v1/artifacts/"+art+"/access", owner, nil, &access)
	makerSession := access["maker"].(map[string]any)["session_id"].(string)
	note.SessionID = makerSession
	h.mustCall(t, "POST", "/api/v1/replies", owner, note, &sent)
	if to, _ := sent["to"].(map[string]any); to["session_id"] != makerSession {
		t.Fatalf("the comment went to %v", sent)
	}
}

// The server says it can do this, so a new app shows the choices.
func TestVersionSaysEditing(t *testing.T) {
	h := newHarness(t)
	var v spec.Version
	h.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	if !slices.Contains(v.Features, spec.FeatureEditing) {
		t.Fatalf("features %v", v.Features)
	}
}
