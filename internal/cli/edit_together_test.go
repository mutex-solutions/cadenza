package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Two agent sessions and one artifact, through the real commands: asking to
// edit, and the version a post was made from.

// as runs the CLI as another agent session with its own working folder.
func (w *world) as(session string, args ...string) (map[string]any, int) {
	w.t.Helper()
	return w.asIn(session, session, args...)
}

// asIn runs the CLI as an agent session in a working folder, which several
// sessions can share: an agent after /clear stays in its folder.
func (w *world) asIn(folder, session string, args ...string) (map[string]any, int) {
	w.t.Helper()
	was := w.env["CLAUDE_CODE_SESSION_ID"]
	w.env["CLAUDE_CODE_SESSION_ID"] = session
	defer func() { w.env["CLAUDE_CODE_SESSION_ID"] = was }()
	cwd := filepath.Join(w.dir, folder)
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "plan.md"), []byte("# Plan\n\nby "+session+" "+strings.Join(args, " ")), 0o600); err != nil {
		w.t.Fatal(err)
	}
	w.stderr.Reset()
	out, code := w.runFrom(cwd, args...)
	var m map[string]any
	_ = json.Unmarshal([]byte(out), &m)
	return m, code
}

// remembered is the version of the artifact kept in the session's folder.
func (w *world) remembered(session, artifact string) string {
	files, _ := filepath.Glob(filepath.Join(w.dir, session, ".cadenza", "versions", "*", artifact))
	if len(files) != 1 {
		return ""
	}
	b, _ := os.ReadFile(files[0])
	return strings.TrimSpace(string(b))
}

func TestOpenEditAndPostFromAVersion(t *testing.T) {
	w := newWorld(t)
	w.login()
	ctx := context.Background()
	made, code := w.as("maker", "post", "--title", "Plan", "plan.md")
	eq(t, "the first post: exit", code, 0)
	art := made["thread"].(string)
	eq(t, "the first post", []any{made["version"], w.remembered("maker", art)}, []any{float64(1), "1"})

	// Another session reads it at this level, and may not add to it.
	_, code = w.as("other", "post", "--title", "Plan", "--artifact", art, "plan.md")
	eq(t, "a reader's post", []any{code != 0, strings.Contains(w.stderr.String(), "--edit")}, []any{true, true})
	asked, code := w.as("other", "open", art, "--edit", "--reason", "to add the costs")
	eq(t, "asking to edit", []any{code, asked["status"]}, []any{spec.ExitWaiting, any(spec.OpenWaiting)})
	reqs, err := w.Permission.Requests(ctx, w.owner)
	must(t, err)
	eq(t, "how many cards", len(reqs.Requests), 1)
	eq(t, "the owner's card", []any{reqs.Requests[0].Wants, reqs.Requests[0].Reason}, []any{spec.WantsEdit, "to add the costs"})
	must(t, w.Permission.DecideRequest(ctx, w.owner, reqs.Requests[0].ID, permissiondomain.DecisionAllowEdit))
	got, code := w.as("other", "open", art, "--edit")
	eq(t, "after Allow editing", []any{code, got["status"], got["can_edit"], got["version"], w.remembered("other", art)},
		[]any{spec.ExitOK, any(spec.OpenEditable), true, float64(1), "1"})
	two, code := w.as("other", "post", "--title", "Plan", "--artifact", art, "plan.md")
	eq(t, "the editor's version", []any{code, two["version"], w.remembered("other", art)}, []any{0, float64(2), "2"})
	w.makerCatchesUp(t, art)
	v, err := w.Library.ThreadView(ctx, w.owner, art)
	must(t, err)
	eq(t, "how many versions", len(v.Posts), 3)
	eq(t, "made from", []int{v.Posts[1].BaseVersion, v.Posts[2].BaseVersion}, []int{1, 2})
}

// makerCatchesUp: the maker's text was made from version 1, so its post is
// refused until it has opened version 2; then the editor's is stale.
func (w *world) makerCatchesUp(t *testing.T, art string) {
	t.Helper()
	_, code := w.as("maker", "post", "--title", "Plan", "--artifact", art, "plan.md")
	eq(t, "the maker over an unseen version", []any{code != 0, strings.Contains(w.stderr.String(), "version 2")}, []any{true, true})
	got, code := w.as("maker", "open", art)
	eq(t, "the maker opens version 2", []any{code, got["can_edit"], w.remembered("maker", art)}, []any{0, true, "2"})
	three, code := w.as("maker", "post", "--title", "Plan", "--artifact", art, "plan.md", "--summary", "after reading 2")
	eq(t, "the maker from version 2", []any{code, three["version"]}, []any{0, float64(3)})
	if _, code := w.as("other", "post", "--title", "Plan", "--artifact", art, "plan.md", "--summary", "stale"); code == 0 {
		t.Fatal("the editor's post from version 2 went in over version 3")
	}
}

// eq fails unless got is want.
func eq(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %+v, want %+v", what, got, want)
	}
}

// View only: the agent reads and is told it can't edit.
func TestOpenEditViewOnly(t *testing.T) {
	w := newWorld(t)
	w.login()
	ctx := context.Background()
	made, _ := w.as("maker", "post", "--title", "Plan", "plan.md")
	art := made["thread"].(string)
	if _, code := w.as("other", "open", art, "--edit"); code != spec.ExitWaiting {
		t.Fatalf("asking: exit %d", code)
	}
	reqs, _ := w.Permission.Requests(ctx, w.owner)
	if err := w.Permission.DecideRequest(ctx, w.owner, reqs.Requests[0].ID, permissiondomain.DecisionAllowSession); err != nil {
		t.Fatal(err)
	}
	if _, code := w.as("other", "open", art, "--edit"); code != spec.ExitNotAllowed || !strings.Contains(w.stderr.String(), "you can read "+art+", not edit it") {
		t.Fatalf("View only: exit %d: %s", code, w.stderr.String())
	}
	if got, code := w.as("other", "open", art); code != 0 || got["can_edit"] == true {
		t.Fatalf("it still reads: exit %d: %v", code, got)
	}
}

// A server from before editing together answers an edit request as one to
// read: the CLI says so and never reports that the agent may edit.
func TestOpenEditOnAnOlderServer(t *testing.T) {
	f := newFakeAPI(t)
	readable(f)
	f.answer("POST "+openPath+"/request", spec.OpenRequestOutput{Status: spec.OpenReadable})
	r := f.run("", "open", openID, "--edit")
	if r.code != spec.ExitNotAllowed || !strings.Contains(r.errOut.String(), "0.3.5") || strings.Contains(r.out.String(), "editable") {
		t.Fatalf("exit %d: %s %s", r.code, r.out.String(), r.errOut.String())
	}
	var in spec.OpenRequestInput
	f.body("POST "+openPath+"/request", &in)
	if !in.Edit {
		t.Fatal("the request didn't ask to edit")
	}
}

// The remembered version is a hint read with care: it never goes down, and
// anything odd in its place counts as not knowing.
func TestRememberedVersion(t *testing.T) {
	dir := t.TempDir()
	c := &client{a: &App{Cwd: dir}, server: "http://localhost", sess: agentSession{Agent: "codex", ID: "one"}}
	id := "t_" + strings.Repeat("a", 26)
	if c.knownVersion(id) != 0 {
		t.Fatal("nothing remembered yet")
	}
	c.rememberVersion(id, 3)
	c.rememberVersion(id, 2)
	c.rememberVersion(id, 0)
	if c.knownVersion(id) != 3 {
		t.Fatalf("remembered %d, want 3", c.knownVersion(id))
	}
	c.rememberVersion("../escape", 9)
	if _, err := os.Stat(filepath.Join(dir, ".cadenza", "escape")); err == nil || c.knownVersion("../escape") != 0 {
		t.Fatal("an id that is no file name was used as one")
	}
	path := c.versionFile(id)
	for name, write := range map[string]func() error{
		"not a number": func() error { return os.WriteFile(path, []byte("many"), 0o600) },
		"negative":     func() error { return os.WriteFile(path, []byte("-4"), 0o600) },
		"too long":     func() error { return os.WriteFile(path, []byte(strings.Repeat("9", 40)), 0o600) },
	} {
		if err := write(); err != nil {
			t.Fatal(err)
		}
		if got := c.knownVersion(id); got != 0 {
			t.Fatalf("%s: read as %d", name, got)
		}
	}
	// A link in its place is not read, and not written through.
	target := filepath.Join(dir, "elsewhere")
	if err := os.WriteFile(target, []byte("7"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(path)
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if got := c.knownVersion(id); got != 0 {
		t.Fatalf("a link: read as %d", got)
	}
	c.rememberVersion(id, 8)
	if b, _ := os.ReadFile(filepath.Join(dir, "elsewhere")); string(b) != "7" {
		t.Fatalf("wrote through a link: %q", b)
	}
}

// The inbox tells an editor of versions others add, never of its own.
func TestInboxLeavesOutYourOwnVersion(t *testing.T) {
	w := newWorld(t)
	w.login()
	_, err := w.Permission.SetAgentsEdit(context.Background(), w.owner, string(permissiondomain.AgentsEditEachOther))
	must(t, err)
	made, code := w.as("maker", "post", "--title", "Plan", "plan.md")
	eq(t, "the first post: exit", code, 0)
	art := made["thread"].(string)
	_, code = w.as("other", "open", art, "--edit")
	eq(t, "opening it: exit", code, 0)
	two, code := w.as("other", "post", "--title", "Plan", "--artifact", art, "plan.md")
	eq(t, "the editor's version", []any{code, two["version"]}, []any{0, float64(2)})
	in, code := w.as("other", "inbox")
	eq(t, "the inbox after its own version", []any{code, in["updates"]}, []any{0, any(nil)})

	_, code = w.as("maker", "open", art)
	eq(t, "the maker opens version 2: exit", code, 0)
	_, code = w.as("maker", "post", "--title", "Plan", "--artifact", art, "plan.md")
	eq(t, "the maker's version: exit", code, 0)
	in, _ = w.as("other", "inbox")
	ups, _ := in["updates"].([]any)
	if len(ups) != 1 || ups[0].(map[string]any)["version"] != float64(3) {
		t.Fatalf("the inbox after the maker's version 3: %v", in)
	}
}
