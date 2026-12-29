package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A page in place of an answer's file is not that file: a wait gets the file
// once the server is back, and the inbox keeps the answer until then.
func TestAPageIsNotSavedAsAnAnswersFile(t *testing.T) {
	const notes = "the notes"
	sum := sha256.Sum256([]byte(notes))
	for _, command := range []string{"wait", "inbox"} {
		h, f := newCLIHarness(t), newFakeAPI(t)
		h.pair(f.srv.URL)
		answer := spec.Response{ID: "r_1", Text: "see the file", Files: []spec.ResponseFile{{
			FileRef: media.FileRef{SHA256: hex.EncodeToString(sum[:]), Type: "text/plain", Name: "notes.txt"}, URL: f.srv.URL + "/notes"}}}
		f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &answer})
		f.answer("GET /api/v1/responses", spec.ResponsesOutput{Items: []spec.Response{answer}})
		f.answer(ackCall, map[string]bool{"ok": true})
		f.handle("GET /notes", func(w http.ResponseWriter, r *http.Request) {
			if f.called("GET /notes") == 1 {
				foreignPages["sign-in page"](w, r)
				return
			}
			_, _ = w.Write([]byte(notes))
		})
		saved := filepath.Join(h.cwd, ".cadenza", "responses", "r_1", "notes.txt")
		if command == "inbox" {
			if _, errOut, code := h.run("inbox"); code != spec.ExitUnreachable || f.called(ackCall) != 0 {
				t.Errorf("inbox: exit %d after %d pick-ups: %s", code, f.called(ackCall), errOut)
			}
			if _, errOut, code := h.run("inbox"); code != spec.ExitOK {
				t.Errorf("inbox again: exit %d: %s", code, errOut)
			}
		} else if _, errOut, code := h.run("wait", "q_1"); code != spec.ExitAnswered || len(h.sleeps) != 1 {
			t.Errorf("wait: exit %d after %d retries: %s", code, len(h.sleeps), errOut)
		}
		if got, err := os.ReadFile(saved); err != nil || string(got) != notes {
			t.Errorf("%s saved %q %v", command, got, err)
		}
	}
}

// A page in place of an artifact's file is not that file either: open keeps
// none of it and doesn't say that the version was seen.
func TestAPageIsNotSavedAsAnArtifactsFile(t *testing.T) {
	f := newFakeAPI(t)
	readable(f)
	f.handle("GET /blob/"+shaA, foreignPages["sign-in page"])
	r := f.run("", "open", openID)
	if r.code != spec.ExitUnreachable || f.called(ackCall) != 0 {
		t.Errorf("exit %d after %d pick-ups: %s", r.code, f.called(ackCall), r.errOut.String())
	}
	if got, err := os.ReadFile(filepath.Join(r.cwd, ".cadenza", "artifacts", openID, "rules.md")); !os.IsNotExist(err) {
		t.Errorf("kept %q %v", got, err)
	}
}

// A file that is a web page itself is told from a proxy's page by its hash.
func TestAPageIsNotSavedAsAnAnswersWebPage(t *testing.T) {
	const report = "<!DOCTYPE html><html><title>Report</title></html>"
	sum := sha256.Sum256([]byte(report))
	h, f := newCLIHarness(t), newFakeAPI(t)
	h.pair(f.srv.URL)
	answer := spec.Response{ID: "r_1", Text: "see the page", Files: []spec.ResponseFile{{
		FileRef: media.FileRef{SHA256: hex.EncodeToString(sum[:]), Type: media.TypeHTML, Name: "report.html"}, URL: f.srv.URL + "/report"}}}
	f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &answer})
	f.answer(ackCall, map[string]bool{"ok": true})
	f.handle("GET /report", func(w http.ResponseWriter, r *http.Request) {
		if f.called("GET /report") == 1 {
			foreignPages["sign-in page"](w, r)
			return
		}
		_, _ = w.Write([]byte(report))
	})
	if _, errOut, code := h.run("wait", "q_1"); code != spec.ExitAnswered || len(h.sleeps) != 1 {
		t.Errorf("exit %d after %d retries: %s", code, len(h.sleeps), errOut)
	}
	if got, err := os.ReadFile(filepath.Join(h.cwd, ".cadenza", "responses", "r_1", "report.html")); err != nil || string(got) != report {
		t.Errorf("saved %q %v", got, err)
	}
}
