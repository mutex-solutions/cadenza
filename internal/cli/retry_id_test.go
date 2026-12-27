package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// wantOwnIDs checks that each call got its own retry id and that calling
// again gives the same one.
func wantOwnIDs(t *testing.T, names []string, id func(i int) string) {
	t.Helper()
	seen := map[string]string{}
	for i, name := range names {
		got := id(i)
		if got == "" || got != id(i) {
			t.Errorf("%s: a repeat changed the retry id", name)
		}
		if other, ok := seen[got]; ok {
			t.Errorf("%s has the retry id of %s, so the server would drop it", name, other)
		}
		seen[got] = name
	}
}

// Questions that differ only beside their text are different questions, but for
// --waiting: the server marks the open one (TestWaitingIsNoOtherQuestion).
func TestAskRetryIDCoversEveryFlag(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/questions", spec.AskOutput{QuestionID: "q_1", ThreadID: "t_1"})
	base := []string{"ask", "Proceed?", "--why", "A", "--if-yes", "go", "--if-no", "stop"}
	names := []string{"base"}
	calls := [][]string{base}
	for _, extra := range [][]string{{"--why", "B"}, {"--if-yes", "B"}, {"--if-no", "B"}, {"--title", "B"}, {"--notify-title", "B"}} {
		names = append(names, extra[0])
		calls = append(calls, append(append([]string{}, base...), extra...))
	}
	wantOwnIDs(t, names, func(i int) string {
		if r := f.run("", calls[i]...); r.code != 0 {
			t.Fatalf("%v: %d %s", calls[i], r.code, r.errOut.String())
		}
		var in spec.AskInput
		f.body("POST /api/v1/questions", &in)
		return in.RetryID
	})
}

func TestPostRetryIDCoversEveryFlag(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/posts", spec.ShowOutput{ThreadID: "t_1", PostID: "p_1"})
	base := []string{"post", "--title", "Report", "--template", "note", "--data", `{"body":"v1"}`}
	names := []string{"base", "--review", "--notify-title", "--summary"}
	calls := [][]string{base, append(append([]string{}, base...), "--review"), append(append([]string{}, base...), "--notify-title", "N"),
		append(append([]string{}, base...), "--summary", "S")}
	wantOwnIDs(t, names, func(i int) string {
		if r := f.run("", calls[i]...); r.code != 0 {
			t.Fatalf("%v: %d %s", calls[i], r.code, r.errOut.String())
		}
		var in spec.ShowInput
		f.body("POST /api/v1/posts", &in)
		return in.RetryID
	})
}

// The post tool of `cadenza mcp` keeps review and file_refs on content that
// was posted before, and takes a post of file_refs alone.
func TestMCPPostKeepsReviewAndFileRefs(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	f.answer("GET /api/v1/version", spec.Version{Features: spec.ServerFeatures()})
	f.answer("POST /api/v1/posts", spec.ShowOutput{ThreadID: "t_1", PostID: "p_1"})
	b := &localBackend{a: h.app(io.Discard, io.Discard), f: &flags{values: map[string][]string{}, bools: map[string]bool{}}}
	ref := func(c string) media.FileRef {
		return media.FileRef{SHA256: strings.Repeat(c, 64), Size: 1, Type: media.TypePNG, Name: c + ".png"}
	}
	post := func(in mcptools.ShowArgs) spec.ShowInput {
		t.Helper()
		if _, err := b.Show(context.Background(), in); err != nil {
			t.Fatalf("%+v: %v", in, err)
		}
		var sent spec.ShowInput
		f.body("POST /api/v1/posts", &sent)
		return sent
	}
	note := func(in mcptools.ShowArgs) mcptools.ShowArgs {
		in.Title, in.Template, in.Data = "Report", "note", map[string]any{"body": "v1"}
		return in
	}
	names := []string{"plain", "review", "file_refs", "other file_refs", "file_refs alone"}
	calls := []mcptools.ShowArgs{note(mcptools.ShowArgs{}), note(mcptools.ShowArgs{Review: true}), note(mcptools.ShowArgs{FileRefs: []media.FileRef{ref("a")}}),
		note(mcptools.ShowArgs{FileRefs: []media.FileRef{ref("b")}}), {Title: "File", FileRefs: []media.FileRef{ref("a")}}}
	wantOwnIDs(t, names, func(i int) string { return post(calls[i]).RetryID })
	if post(note(mcptools.ShowArgs{Lang: "vi"})).Lang != "vi" {
		t.Error("language was not sent")
	}
	if !post(calls[1]).Review {
		t.Error("review was not sent")
	}
	if sent := post(calls[2]); len(sent.Attachments) != 2 || sent.Attachments[1].File.SHA256 != ref("a").SHA256 {
		t.Errorf("with a template: attachments %+v", sent.Attachments)
	}
	if sent := post(calls[4]); len(sent.Attachments) != 1 || sent.Attachments[0].File.SHA256 != ref("a").SHA256 {
		t.Errorf("file_refs alone: attachments %+v", sent.Attachments)
	}
}

// Ids that look automatic are asked again after an answer, so ask refuses
// them from the person or agent, before it reaches the server.
func TestAskRefusesARetryIDThatLooksAutomatic(t *testing.T) {
	for _, id := range []string{"auto-demo", "cli-demo"} {
		f := newFakeAPI(t)
		r := f.run("", "ask", "Ship?", "--why", "w", "--if-yes", "y", "--if-no", "n", "--retry-id", id)
		if r.code != spec.ExitError || !strings.Contains(r.errOut.String(), "--retry-id my-"+id) || len(f.calls) != 0 {
			t.Errorf("%s: exit %d after %v: %s", id, r.code, f.calls, r.errOut.String())
		}
	}
}

func TestPostChecksLanguageBeforeUpload(t *testing.T) {
	page := filepath.Join(t.TempDir(), "plan.html")
	if err := os.WriteFile(page, []byte("<p>plan</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for lang, want := range map[string]string{"vi": "too old", "vi_VN": "BCP 47"} {
		t.Run(lang, func(t *testing.T) {
			f := newFakeAPI(t)
			f.answer("GET /api/v1/version", spec.Version{Server: "0.3.5", API: 1, Features: []string{spec.FeatureQuestions}})
			f.answer("POST /api/v1/posts", spec.ShowOutput{ThreadID: "t_1", PostID: "p_1"})
			f.answer("POST /api/v1/uploads", spec.UploadResponse{})
			h := newCLIHarness(t)
			h.pair(f.srv.URL)
			b := &localBackend{a: h.app(io.Discard, io.Discard), f: &flags{values: map[string][]string{}, bools: map[string]bool{}}}
			r := f.run("", "post", "--title", "Plan", "--lang", lang, page)
			if r.code != spec.ExitError || !strings.Contains(r.errOut.String(), want) {
				t.Errorf("CLI: exit %d, stderr %s", r.code, r.errOut.String())
			}
			if _, err := b.Show(t.Context(), mcptools.ShowArgs{Title: "Plan", Lang: lang, Files: []string{page}}); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("MCP: %v", err)
			}
			if f.called("POST /api/v1/uploads") != 0 || f.called("POST /api/v1/posts") != 0 {
				t.Errorf("unexpected uploads or posts: %v", f.calls)
			}
		})
	}
}
