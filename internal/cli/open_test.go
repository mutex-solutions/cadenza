package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

var (
	openID   = "t_" + strings.Repeat("a", 26)
	openPath = "/api/v1/artifacts/" + openID
	shaA     = shaOf(bytesA)
	shaB     = shaOf(bytesB)
)

// What the files shaA and shaB hold.
const (
	bytesA = "bytes of a"
	bytesB = "bytes of b"
)

// readable makes the artifact readable, with a file and a template slot
// file in its latest version. The template's chart has a row with a hash of
// its own, which is no file: the fake has none under it.
func readable(f *fakeAPI) {
	data, _ := json.Marshal(template.View{Template: "ui-change", Slots: []template.ViewSlot{
		{Name: "after", Block: template.BlockImage, Value: map[string]any{"file": media.FileRef{SHA256: shaB, Name: "after.webp"}}},
		{Name: "sizes", Block: template.BlockChart, Value: map[string]any{"data": map[string]any{"values": []any{
			map[string]any{"name": "app.tar.gz", "sha256": strings.Repeat("c", 64), "size": 12}}}}}}})
	f.answer("GET "+openPath, spec.ArtifactContent{Artifact: spec.ArtifactEntry{ID: openID, Title: "Copy rules", Access: spec.AccessRead},
		Version: 2, Posts: []spec.PostView{{ID: "p_1", Seq: 1}, {ID: "p_2", Seq: 2, Attachments: []spec.AttachmentView{
			{Index: 0, File: &media.FileRef{SHA256: shaA, Name: "rules.md"}}, {Index: 1, Template: "ui-change", Data: data}}}}})
	for body, sha := range map[string]string{bytesA: shaA, bytesB: shaB} {
		f.answer("GET /api/v1/files/"+sha, spec.FileURL{URL: f.srv.URL + "/blob/" + sha})
		f.handle("GET /blob/"+sha, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	}
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
}

// askOnly makes the artifact listed but not readable, and the request wait.
func askOnly(f *fakeAPI) {
	f.refuse("GET "+openPath, http.StatusForbidden, "forbidden", "thread "+openID+" is not readable at your access level", "ask")
	f.answer("POST "+openPath+"/request", spec.OpenRequestOutput{Status: spec.OpenWaiting, RequestID: "ar_1"})
}

func TestOpenReadablePrintsAndSavesFiles(t *testing.T) {
	f := newFakeAPI(t)
	readable(f)
	r := f.run("", "open", openID)
	if r.code != spec.ExitOK {
		t.Fatalf("exit %d: %s %s", r.code, r.out.String(), r.errOut.String())
	}
	var got opened
	if err := json.Unmarshal(r.out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Status != spec.OpenReadable || got.Version != 2 || got.Post == nil || got.Post.ID != "p_2" || len(got.Files) != 2 {
		t.Fatalf("printed %+v", got)
	}
	dir := filepath.Join(r.cwd, ".cadenza", "artifacts", openID)
	for name, want := range map[string]string{"rules.md": "bytes of a", "after.webp": "bytes of b"} {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != want {
			t.Fatalf("%s: %q %v", name, b, err)
		}
	}
	if f.called("POST "+openPath+"/request") != 0 {
		t.Fatal("a readable artifact needs no request")
	}
	var ack spec.AckInput
	f.body("POST /api/v1/responses/ack", &ack)
	if len(ack.Versions) != 1 || ack.Versions[0] != (spec.ArtifactVersion{ArtifactID: openID, Version: 2}) {
		t.Fatalf("the version read is acknowledged once files are saved: %+v", ack)
	}
}

// An agent reads that it can't edit, rather than nothing. A server from before
// agents could edit together says nothing about it, so neither does the CLI:
// the agent may well have made the artifact.
func TestOpenSaysWhetherYouCanEdit(t *testing.T) {
	const post = `{"id":"p_1","seq":1,"title":"Plan","attachments":[],"created_at":1`
	for name, c := range map[string]struct{ said, want string }{
		"no":                 {`"can_edit":false,"posts":[` + post + `,"made_by":{"kind":"agent"}}]`, `"can_edit":false`},
		"yes":                {`"can_edit":true,"posts":[` + post + `,"made_by":{"kind":"agent"}}]`, `"can_edit":true`},
		"a server of 0.3.5":  {`"posts":[` + post + `,"made_by":{"kind":"agent"}}]`, `"can_edit":false`},
		"a server before it": {`"posts":[` + post + `}]`, ""},
		"no, without a post": {`"can_edit":false,"posts":[]`, `"can_edit":false`},
		"nothing at all":     {`"posts":[]`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeAPI(t)
			f.handle("GET "+openPath, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, `{"artifact":{"id":"`+openID+`","title":"Plan"},"version":1,`+c.said+`}`)
			})
			f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
			r := f.run("", "open", openID)
			if r.code != 0 || !strings.Contains(r.out.String(), c.want) || (c.want == "" && strings.Contains(r.out.String(), "can_edit")) {
				t.Fatalf("exit %d, want %q: %s %s", r.code, c.want, &r.out, &r.errOut)
			}
		})
	}
}

// A question kept without a post of its own has nothing that names its maker:
// a reader still reads that it can't edit.
func TestOpenSaysYouCannotEditAnArtifactWithoutPosts(t *testing.T) {
	w := newWorld(t)
	w.login()
	_, maker := w.Session(t, w.Machine(t, "maker"), "author")
	q, err := w.Library.Ask(context.Background(), maker, library.AskInput{Title: "Plan", Text: "Which?", RetryID: "r1", NewThread: true})
	must(t, err)
	_, err = w.Permission.SetLevel(context.Background(), w.owner, spec.LevelAllAgents)
	must(t, err)
	got, code := w.as("reader", "open", q.ThreadID)
	eq(t, "exit, status, version, can_edit", []any{code, got["status"], got["version"], got["can_edit"]}, []any{0, "readable", float64(0), false})
}

func TestLocalMCPOpenHTML(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	f.answer("GET "+openPath, spec.ArtifactContent{Artifact: spec.ArtifactEntry{ID: openID}, Version: 1,
		Posts: []spec.PostView{{Summary: "Hi", SummaryHTML: "<p>Hi</p>"}}})
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
	b := &localBackend{a: h.app(io.Discard, io.Discard), f: &flags{}}
	for _, html := range []bool{false, true} {
		out, err := b.Open(t.Context(), mcptools.OpenArgs{Artifact: openID, HTML: html})
		if err != nil {
			t.Fatal(err)
		}
		post := out.(opened).Post
		if post.Summary != "Hi" || (post.SummaryHTML != "") != html {
			t.Fatalf("html=%t: %+v", html, post)
		}
	}
}

func TestOpenNotReadableAsksAndExits2(t *testing.T) {
	f := newFakeAPI(t)
	askOnly(f)
	r := f.run("", "open", openID, "--reason", "need the rules")
	if r.code != spec.ExitWaiting || !strings.Contains(r.out.String(), `"status":"waiting"`) || !strings.Contains(r.out.String(), `"request":"ar_1"`) {
		t.Fatalf("exit %d: %s %s", r.code, r.out.String(), r.errOut.String())
	}
	var in spec.OpenRequestInput
	f.body("POST "+openPath+"/request", &in)
	if in.Reason != "need the rules" {
		t.Fatalf("reason %+v", in)
	}
}

func TestOpenWaitsForTheOwner(t *testing.T) {
	f := newFakeAPI(t)
	askOnly(f)
	f.handle("GET /api/v1/access-requests/ar_1/wait", func(w http.ResponseWriter, r *http.Request) {
		readable(f) // the owner allowed it: the artifact reads now
		_ = json.NewEncoder(w).Encode(spec.OpenRequestOutput{Status: spec.OpenReadable, RequestID: "ar_1"})
	})
	r := f.run("", "open", openID, "--wait", "--timeout", "1m")
	if r.code != spec.ExitOK || !strings.Contains(r.out.String(), `"status":"readable"`) {
		t.Fatalf("exit %d: %s %s", r.code, r.out.String(), r.errOut.String())
	}

	f = newFakeAPI(t)
	askOnly(f)
	f.answer("GET /api/v1/access-requests/ar_1/wait", spec.OpenRequestOutput{Status: spec.OpenDenied, RequestID: "ar_1"})
	r = f.run("", "open", openID, "--timeout", "1m")
	if r.code != spec.ExitNotAllowed || !strings.Contains(r.errOut.String(), "said no") {
		t.Fatalf("denied: exit %d: %s", r.code, r.errOut.String())
	}
}

// What open and wait say while a request waits names a command that works.
func TestAWaitingOpenNamesTheWayToWait(t *testing.T) {
	f := newFakeAPI(t)
	askOnly(f)
	r := f.run("", "open", openID, "--json")
	if !strings.Contains(r.out.String(), "open "+openID+" again later, with --wait for the answer") {
		t.Errorf("hint: %s", r.out.String())
	}
	r = f.run("", "wait", "ar_"+strings.Repeat("a", 26))
	if r.code != spec.ExitError || !strings.Contains(r.errOut.String(), "--wait`: it waits for your human") {
		t.Errorf("wait on an access request: exit %d: %s", r.code, r.errOut.String())
	}
}

func TestAFlagBeforeTheCommandSaysWhereItGoes(t *testing.T) {
	// A flag every command takes may come first; any other flag may not.
	r := newFakeAPI(t).run("", "--title=Plan", "status")
	if said := r.errOut.String(); r.code != spec.ExitError || !strings.Contains(said, "only the flags every command takes may, such as --json") ||
		strings.Contains(said, "flags go after the command") {
		t.Errorf("exit %d: %s", r.code, said)
	}
	if r = newFakeAPI(t).run("", "--json", "version"); r.code != spec.ExitOK {
		t.Errorf("--json first: exit %d: %s", r.code, r.errOut.String())
	}
}

func TestOpenNotFoundAndRefusalsExit3(t *testing.T) {
	f := newFakeAPI(t)
	f.refuse("GET "+openPath, http.StatusNotFound, "not_found", "thread "+openID+" not found", "run `cadenza list`")
	r := f.run("", "open", openID)
	if r.code != spec.ExitNotAllowed || !strings.Contains(r.errOut.String(), `"kind":"not_found"`) {
		t.Fatalf("not found: exit %d: %s", r.code, r.errOut.String())
	}

	f = newFakeAPI(t)
	askOnly(f)
	limit := "this session already has 5 access requests waiting (the limit is 5)"
	f.refuse("POST "+openPath+"/request", http.StatusForbidden, "forbidden", limit, "carry on with what you can read")
	r = f.run("", "open", openID)
	if r.code != spec.ExitNotAllowed || !strings.Contains(r.errOut.String(), limit) || !strings.Contains(r.errOut.String(), `"fix":"carry on`) {
		t.Fatalf("6th request: exit %d: %s", r.code, r.errOut.String())
	}
}

func TestOpenUnreachableExits5(t *testing.T) {
	f := newFakeAPI(t)
	f.srv.Close()
	if r := f.run("", "open", openID); r.code != spec.ExitUnreachable {
		t.Fatalf("exit %d: %s", r.code, r.errOut.String())
	}
}

func TestOpenByTitleAndList(t *testing.T) {
	f := newFakeAPI(t)
	readable(f)
	f.answer("GET /api/v1/artifacts", spec.ArtifactList{Artifacts: []spec.ArtifactEntry{
		{ID: openID, Title: "Copy rules", Access: spec.AccessRead},
		{ID: "t_" + strings.Repeat("b", 26), Title: "Copy rules v2", Access: spec.AccessAsk},
		{ID: "t_" + strings.Repeat("c", 26), Title: "Copy rules v2", Access: spec.AccessAsk},
	}})
	if r := f.run("", "open", "copy", "rules"); r.code != spec.ExitOK {
		t.Fatalf("an exact title opens: exit %d %s", r.code, r.errOut.String())
	}
	r := f.run("", "open", "Copy rules v2")
	if r.code != spec.ExitError || !strings.Contains(r.errOut.String(), "matches 2 artifacts") {
		t.Fatalf("two matches list them: exit %d %s", r.code, r.errOut.String())
	}
	if r := f.run("", "list"); r.code != 0 || !strings.Contains(r.out.String(), `"access":"ask"`) {
		t.Fatalf("list: %d %s", r.code, r.out.String())
	}
	if r := f.run("", "open"); r.code != spec.ExitError {
		t.Fatal("open needs an id")
	}
}

func TestInboxAcknowledgesNewVersions(t *testing.T) {
	f := newFakeAPI(t)
	up := spec.ArtifactUpdate{ArtifactVersion: spec.ArtifactVersion{ArtifactID: openID, Version: 4}, Title: "Copy rules", Text: "Copy rules: version 4"}
	f.answer("GET /api/v1/responses", spec.ResponsesOutput{NextStep: "x", Items: []spec.Response{}, Updates: []spec.ArtifactUpdate{up}})
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
	r := f.run("", "inbox")
	if r.code != 0 || !strings.Contains(r.out.String(), "Copy rules: version 4") {
		t.Fatalf("inbox: %d %s %s", r.code, r.out.String(), r.errOut.String())
	}
	var ack spec.AckInput
	f.body("POST /api/v1/responses/ack", &ack)
	if len(ack.Versions) != 1 || ack.Versions[0] != up.ArtifactVersion {
		t.Fatalf("ack %+v", ack)
	}
	if f.run("", "inbox", "--no-ack"); f.called("POST /api/v1/responses/ack") != 1 {
		t.Fatal("--no-ack acknowledges nothing")
	}
}

func TestAskReview(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/questions", spec.AskOutput{QuestionID: "q_1", ThreadID: "t_1"})
	if r := f.run("", "ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Ship it?", "--review"); r.code != 0 || !strings.Contains(r.out.String(), "cadenza wait q_1") {
		t.Fatalf("ask: %d %s", r.code, r.out.String())
	}
	var in spec.AskInput
	f.body("POST /api/v1/questions", &in)
	if !in.Review || in.Text != "Ship it?" {
		t.Fatalf("ask body %+v", in)
	}
}

// An answer the owner takes back between wait and its acknowledgement is
// never shown: the question is open again.
func TestWaitIgnoresAnAnswerTakenBack(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered,
		Answer: &spec.Response{ID: "r_1", Kind: spec.ReplyAnswer, Choice: "yes"}})
	f.refuse("POST /api/v1/responses/ack", http.StatusNotFound, "not_found", "reply r_1 was taken back", "wait again")
	r := f.run("", "wait", "q_1", "--timeout", "0")
	if r.code != spec.ExitStillOpen || strings.Contains(r.out.String(), "yes") || !strings.Contains(r.out.String(), `"status":"open"`) {
		t.Fatalf("exit %d: %s %s", r.code, r.out.String(), r.errOut.String())
	}
}

// A correction taken back in the same moment leaves the answer it corrected:
// wait prints that one, and never calls the question open.
func TestWaitGivesTheAnswerACorrectionLeaves(t *testing.T) {
	f := newFakeAPI(t)
	polls := 0
	f.handle("GET /api/v1/questions/q_1/wait", func(w http.ResponseWriter, _ *http.Request) {
		ans := spec.Response{ID: "r_2", Kind: spec.ReplyAnswer, Choice: "no", Correction: true}
		if polls++; polls > 1 {
			ans = spec.Response{ID: "r_1", Kind: spec.ReplyAnswer, Choice: "yes"}
		}
		_ = json.NewEncoder(w).Encode(spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &ans})
	})
	f.handle("POST /api/v1/responses/ack", func(w http.ResponseWriter, _ *http.Request) {
		var in spec.AckInput
		f.body("POST /api/v1/responses/ack", &in)
		if in.ReplyIDs[0] == "r_2" {
			writeFakeError(w, http.StatusNotFound, "not_found", "reply r_2 was taken back", "")
			return
		}
		_, _ = w.Write([]byte("{}"))
	})
	r := f.run("", "wait", "q_1", "--timeout", "0")
	if r.code != spec.ExitAnswered || !strings.Contains(r.out.String(), "yes") {
		t.Fatalf("exit %d: %s %s", r.code, r.out.String(), r.errOut.String())
	}
}

// An answer the server keeps giving but never lets this session acknowledge
// ends the wait with the server's reason, with or without a deadline.
func TestWaitStopsAtAnAnswerThatIsNotForThisSession(t *testing.T) {
	for _, correction := range []bool{true, false} {
		for _, args := range [][]string{{"wait", "q_1", "--timeout", "0"}, {"wait", "q_1"}} {
			f := newFakeAPI(t)
			polls := 0
			f.handle("GET /api/v1/questions/q_1/wait", func(w http.ResponseWriter, _ *http.Request) {
				if polls++; polls > 4 {
					writeFakeError(w, http.StatusConflict, "conflict", "the wait did not stop", "")
					return
				}
				ans := spec.Response{ID: "r_2", Kind: spec.ReplyAnswer, Choice: "no", Correction: correction}
				_ = json.NewEncoder(w).Encode(spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &ans})
			})
			f.refuse("POST /api/v1/responses/ack", http.StatusNotFound, "not_found", "reply r_2 is not for this session", "")
			r := f.run("", args...)
			if polls > 2 || strings.Contains(r.out.String(), `"choice"`) {
				t.Fatalf("%v, correction %t: %d polls, exit %d: %s %s", args, correction, polls, r.code, r.out.String(), r.errOut.String())
			}
			if len(args) == 2 && !strings.Contains(r.errOut.String(), "not for this session") {
				t.Fatalf("the reason is missing: %s", r.errOut.String())
			}
		}
	}
}

// Corrections sent and taken back one after another can't hold a wait past
// its deadline.
func TestWaitStopsAtItsDeadlineWhileCorrectionsComeAndGo(t *testing.T) {
	f := newFakeAPI(t)
	polls := 0
	f.handle("GET /api/v1/questions/q_1/wait", func(w http.ResponseWriter, _ *http.Request) {
		if polls++; polls > 4 {
			writeFakeError(w, http.StatusConflict, "conflict", "the wait did not stop", "")
			return
		}
		ans := spec.Response{ID: "r_" + strconv.Itoa(polls), Kind: spec.ReplyAnswer, Choice: "no", Correction: true}
		_ = json.NewEncoder(w).Encode(spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &ans})
	})
	f.refuse("POST /api/v1/responses/ack", http.StatusNotFound, "not_found", "taken back", "")
	if r := f.run("", "wait", "q_1", "--timeout", "0"); r.code != spec.ExitStillOpen || polls != 2 {
		t.Fatalf("%d polls, exit %d: %s", polls, r.code, r.errOut.String())
	}
}

func TestPostFilesWalksTemplateData(t *testing.T) {
	data := json.RawMessage(`{"template":"t","slots":[{"name":"a","block":"image","value":{"file":{"sha256":"` + shaA + `","name":"x.png"}}},` +
		`{"name":"b","block":"gallery","value":[{"file":{"sha256":"` + shaB + `","name":"x.png"}}]},` +
		`{"name":"c","block":"file","value":{"file":{"sha256":"bad"}}}]}`)
	got := postFiles(spec.PostView{Attachments: []spec.AttachmentView{{Data: data}, {File: &media.FileRef{SHA256: shaA, Name: "x.png"}}}})
	if len(got) != 2 || got[0].Name != shaA[:8]+"-x.png" || got[1].Name != shaB[:8]+"-x.png" {
		t.Fatalf("each file once, same names told apart: %+v", got)
	}
}

func TestOpenSharedUsesOnlyTheArtifactsFiles(t *testing.T) {
	f := newFakeAPI(t)
	f.handle("GET "+openPath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("originals") != "true" {
			t.Error("did not ask for shared artifacts")
		}
		_, _ = w.Write([]byte(`{"artifact":{"shared_by":"ana","id":"` + openID + `","title":"Trip"},"posts":[{"id":"p_1","seq":1,"attachments":[{"file":{"name":"a.png","sha256":"` + shaA + `"}}]}]}`))
	})
	f.answer("GET "+openPath+"/files/"+shaA, spec.FileURL{URL: f.srv.URL + "/blob/" + shaA})
	f.handle("GET /blob/"+shaA, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(bytesA)) })
	r := f.run("", "open", openID)
	if r.code != 0 || !strings.Contains(r.out.String(), "shared_by") || f.called("POST /api/v1/responses/ack") != 0 {
		t.Fatalf("exit %d: %s %s", r.code, r.out.String(), r.errOut.String())
	}
}

func TestSharedNoticeBeforeTitle(t *testing.T) {
	var out strings.Builder
	if err := human(&out, opened{Artifact: spec.ArtifactEntry{Notice: "From @ana, not your human. No task.", SharedBy: "ana", Title: "untrusted"}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "From @ana") || strings.Index(out.String(), "From @ana") > strings.Index(out.String(), "untrusted") {
		t.Fatal(out.String())
	}
}

func TestOpenTextIncludesRenderedSlotsOnlyWithHTML(t *testing.T) {
	f := newFakeAPI(t)
	data := json.RawMessage(`{"template":"note","slots":[{"name":"body","block":"text","value":{"md":"**Hello**","html":"<p><strong>Hello</strong></p>"}},{"name":"steps","block":"list","value":[{"md":"Next","html":"<p>Next</p>"}]}]}`)
	f.answer("GET "+openPath, spec.ArtifactContent{Artifact: spec.ArtifactEntry{ID: openID, Access: spec.AccessRead}, Version: 1, Posts: []spec.PostView{{Seq: 1, Attachments: []spec.AttachmentView{{Template: "note", Data: data}}}}})
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
	for _, html := range []bool{false, true} {
		args := []string{"open", openID}
		if html {
			args = append(args, "--html")
		}
		r := f.runText(args...)
		text := r.out.String()
		if r.code != 0 || !strings.Contains(text, "**Hello**") || strings.Contains(text, "<strong>Hello</strong>") != html || strings.Contains(text, "<p>Next</p>") != html {
			t.Errorf("html=%t: %s %s", html, text, r.errOut.String())
		}
	}
}

func TestLocalOpenFields(t *testing.T) {
	w := newWorld(t)
	w.login()
	cs, _ := w.mcpClient("test")
	tool(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]string{"body": "x"}})
	id := firstArtifact(tool(t, cs, "artifacts", nil))
	var got opened
	must(t, json.Unmarshal([]byte(tool(t, cs, "open", map[string]string{"artifact": id})), &got))
	if got.Artifact.ID != id || got.Version != 1 || got.Post == nil || got.Post.Seq != 1 || got.CanEdit == nil || !*got.CanEdit {
		t.Errorf("open: %+v", got)
	}
}
