package cli

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// What counts as having seen a version, through the real commands.

// inFolder runs the CLI as session in one folder that agents share.
func (w *world) inFolder(folder, session string, args ...string) (string, int) {
	w.t.Helper()
	was := w.env["CLAUDE_CODE_SESSION_ID"]
	w.env["CLAUDE_CODE_SESSION_ID"] = session
	defer func() { w.env["CLAUDE_CODE_SESSION_ID"] = was }()
	cwd := filepath.Join(w.dir, folder)
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "plan.md"), []byte("the work, by "+session+" "+strings.Join(args, " ")), 0o600); err != nil {
		w.t.Fatal(err)
	}
	w.stderr.Reset()
	return w.runFrom(cwd, args...)
}

// allowOther lets every session but the maker's edit art.
func (w *world) allowOther(art, folder string) {
	w.t.Helper()
	w.inFolder(folder, "other", "open", art, "--edit")
	reqs, err := w.Permission.Requests(w.t.Context(), w.owner)
	must(w.t, err)
	eq(w.t, "cards", len(reqs.Requests), 1)
	_, err = w.Permission.AddGrant(w.t.Context(), w.owner, permission.GrantInput{ArtifactID: art, Scope: "session", SubjectID: reqs.Requests[0].SessionID, CanEdit: true})
	must(w.t, err)
}

func (w *world) firstVersion(folder string) string {
	w.t.Helper()
	w.login()
	out, code := w.inFolder(folder, "maker", "post", "--title", "Plan", "plan.md")
	eq(w.t, "the first post", code, 0)
	_, rest, _ := strings.Cut(out, `"thread":"`)
	art, _, _ := strings.Cut(rest, `"`)
	return art
}

var optionsPost = []string{"post", "--title", "Which?", "--template", "options", "--data",
	`{"question":"Which one?","options":[{"title":"A","text":"a"},{"title":"B","text":"b"}]}`}

// Two agents work in the same folder. What one opened, the other has not seen.
func TestAgentsInOneFolderKeepTheirOwnVersions(t *testing.T) {
	w := newWorld(t)
	art := w.firstVersion("repo")
	w.allowOther(art, "repo")
	_, code := w.inFolder("repo", "other", "open", art, "--edit")
	eq(t, "the other opens version 1", code, 0)
	_, code = w.inFolder("repo", "other", "post", "--title", "Plan", "--artifact", art, "plan.md")
	eq(t, "the other's version 2", code, 0)
	if out, code := w.inFolder("repo", "maker", "post", "--title", "Plan", "--artifact", art, "plan.md"); code == 0 {
		t.Fatalf("the maker never opened version 2, and its post went in: %s", out)
	}
}

// Posting a question is not seeing the version before it.
func TestAQuestionIsNotSeeingTheVersionBefore(t *testing.T) {
	w := newWorld(t)
	art := w.firstVersion("a")
	w.allowOther(art, "b")
	_, code := w.inFolder("b", "other", "open", art, "--edit")
	eq(t, "the other opens version 1", code, 0)
	_, code = w.inFolder("b", "other", "post", "--title", "Plan", "--artifact", art, "plan.md")
	eq(t, "the other's version 2", code, 0)
	_, code = w.inFolder("a", "maker", append(optionsPost, "--artifact", art)...)
	eq(t, "the maker's question", code, 0)
	if out, code := w.inFolder("a", "maker", "post", "--title", "Plan", "--artifact", art, "plan.md"); code == 0 {
		t.Fatalf("the maker never opened version 2, and its post went in: %s", out)
	}
}

// After a question the artifact's work is still the version before it: open
// gives that one too, or an agent edits what it was never shown.
func TestOpenShowsTheWorkAfterAQuestion(t *testing.T) {
	w := newWorld(t)
	art := w.firstVersion("a")
	w.allowOther(art, "b")
	_, code := w.inFolder("a", "maker", append(optionsPost, "--artifact", art)...)
	eq(t, "the maker's question", code, 0)
	out, code := w.inFolder("b", "other", "open", art, "--edit")
	eq(t, "open", code, 0)
	if !strings.Contains(out, "the work, by maker") {
		t.Fatalf("open shows only the question: %s", out)
	}
}

// What open could not hand over was not seen: when a file or the last call
// fails, the version stays unknown and the next post is refused.
func TestAFailedOpenIsNotSeeing(t *testing.T) {
	content := spec.ArtifactContent{Artifact: spec.ArtifactEntry{ID: openID, Access: spec.AccessRead}, Version: 2,
		Posts: []spec.PostView{{Seq: 2, Attachments: []spec.AttachmentView{{File: &media.FileRef{SHA256: shaA, Name: "rules.md"}}}}}}
	for name, fail := range map[string]func(f *fakeAPI){
		"a file is gone": func(f *fakeAPI) {
			f.refuse("GET /api/v1/files/"+shaA, http.StatusNotFound, "not_found", "missing", "retry")
		},
		"the acknowledgement fails": func(f *fakeAPI) {
			content.Posts[0].Attachments = nil
			f.refuse("POST /api/v1/responses/ack", http.StatusNotFound, "not_found", "gone", "retry")
		},
	} {
		f := newFakeAPI(t)
		f.answer("GET "+openPath, content)
		fail(f)
		r := f.run("", "open", openID)
		if r.code == 0 {
			t.Fatalf("%s: open says it worked: %s", name, r.out.String())
		}
		eq(t, name+": the versions remembered", rememberedIn(r.cwd), []string(nil))
	}
}

// rememberedIn lists the versions a folder remembers, by any session.
func rememberedIn(cwd string) []string {
	var files []string
	_ = filepath.WalkDir(filepath.Join(cwd, ".cadenza", "versions"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	return files
}

// A plan posted for review is the session's own version: the post after it
// builds on it.
func TestAPlanIsAVersionTheSessionKnows(t *testing.T) {
	w := newWorld(t)
	w.login()
	_, code := w.planCheck("# Add sign-in\n\n1. App", "--timeout", "0")
	eq(t, "the plan waits for its review", code, spec.ExitPlanBlocked)
	files := rememberedIn(filepath.Join(w.dir, "work"))
	eq(t, "versions remembered", len(files), 1)
	b, err := os.ReadFile(files[0])
	must(t, err)
	eq(t, "the plan's version", strings.TrimSpace(string(b)), "1")
}

// A picture is sent as WebP. The text posted with it shows it all the same,
// however the agent wrote its path; other images are left alone.
func TestATextShowsThePictureItIsPostedWith(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("img/flow one.png", pngBytes(t, 8, 8))
	text := "![a](img/flow%20one.png) ![b](<./flow one.png> \"t\") ![c](https://x.test/flow%20one.png) ![d](other.png) [e](img/flow%20one.png)"
	w.writeFile("notes.md", []byte(text))
	w.mustRun("post", "--title", "Flow", "notes.md", "img/flow one.png")
	threads, err := w.Library.Inbox(t.Context(), w.owner, false)
	must(t, err)
	v, err := w.Library.ThreadView(t.Context(), w.owner, threads.Threads[0].ID)
	must(t, err)
	eq(t, "the text", v.Posts[0].Summary, "![a](flow%20one.webp) ![b](<flow%20one.webp> \"t\") ![c](https://x.test/flow%20one.png) ![d](other.png) [e](img/flow%20one.png)")
}

// An edit request nobody answered in time is a no, not a wait.
func TestAnExpiredRequestIsNotWaiting(t *testing.T) {
	for _, edit := range []bool{true, false} {
		f := newFakeAPI(t)
		args, wants := []string{"open", openID, "--wait", "--timeout", "1m"}, ""
		if edit {
			args, wants = append(args, "--edit"), spec.WantsEdit
		} else {
			f.refuse("GET "+openPath, http.StatusForbidden, "forbidden", "ask", "ask")
		}
		f.answer("POST "+openPath+"/request", spec.OpenRequestOutput{Status: spec.OpenWaiting, Wants: wants, RequestID: "ar_1"})
		f.answer("GET /api/v1/access-requests/ar_1/wait", spec.OpenRequestOutput{Status: spec.OpenExpired, Wants: wants})
		r := f.run("", args...)
		if r.code != spec.ExitNotAllowed || !strings.Contains(r.out.String(), spec.OpenExpired) {
			t.Fatalf("edit %v: exit %d: %s %s", edit, r.code, r.out.String(), r.errOut.String())
		}
	}
}
