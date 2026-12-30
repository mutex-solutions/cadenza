package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

const (
	questionWait = "GET /api/v1/questions/q_1/wait"
	filesOfOne   = "GET /api/v1/replies/r_1/files"
)

// takenBack is a server whose answer r_1, with a file, is gone when it is
// picked up. ack answers the calls that pick up.
func takenBack(t *testing.T, ack http.HandlerFunc) (*cliHarness, *fakeAPI, spec.Response) {
	t.Helper()
	h, f := newCLIHarness(t), newFakeAPI(t)
	h.pair(f.srv.URL)
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.24", Features: []string{spec.FeatureReplyFiles, spec.FeatureQuestions}})
	f.handle("GET /notes", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, theNotes) })
	f.refuse(filesOfOne, http.StatusNotFound, "not_found", "reply r_1 is not for this session", "")
	f.handle(ackCall, ack)
	return h, f, spec.Response{ID: "r_1", Text: "see the file", Files: []spec.ResponseFile{notesFile(f.srv.URL)}}
}

func goneReply(w http.ResponseWriter, _ *http.Request) {
	writeFakeError(w, http.StatusNotFound, "not_found", "reply r_1 was taken back", "")
}

func writeJSON(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }

func wantNoFile(t *testing.T, what, path string) {
	t.Helper()
	if got, err := os.ReadFile(path); !os.IsNotExist(err) {
		t.Errorf("%s: kept %q %v", what, got, err)
	}
}

// The files of an answer that was taken back before a wait picked it up don't
// stay, whether the server says so when it is picked up or afterwards.
func TestAWaitKeepsNoFilesOfAnAnswerTakenBack(t *testing.T) {
	for name, ack := range map[string]http.HandlerFunc{
		"when it is picked up": goneReply,
		"after a proxy's 502":  func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "proxy", http.StatusBadGateway) },
	} {
		h, f, answer := takenBack(t, ack)
		f.handle(questionWait, func(w http.ResponseWriter, _ *http.Request) {
			if f.called(questionWait) == 1 {
				writeJSON(w, spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &answer})
				return
			}
			writeJSON(w, spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionDismissed})
		})
		if _, errOut, code := h.run("wait", "q_1"); code != spec.ExitDismissed || f.called("GET /notes") != 1 {
			t.Errorf("%s: exit %d: %s", name, code, errOut)
		}
		wantNoFile(t, name, savedNotes(h))
		if _, err := os.Stat(filepath.Dir(savedNotes(h))); !os.IsNotExist(err) {
			t.Errorf("%s: its empty folder stayed: %v", name, err)
		}
	}
}

// A post's wait and the inbox pick up several at once: only the files of the
// one that was taken back go.
func TestOnlyTheFilesOfTheReplyTakenBackGo(t *testing.T) {
	for _, command := range [][]string{{"wait", "p_1"}, {"inbox"}} {
		var f *fakeAPI
		h, f, answer := takenBack(t, func(w http.ResponseWriter, r *http.Request) {
			if f.called(ackCall) == 1 {
				goneReply(w, r)
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
		})
		other := spec.Response{ID: "r_2", Text: "and this", Files: []spec.ResponseFile{notesFile(f.srv.URL)}}
		f.answer("GET /api/v1/replies/r_2/files", spec.ReplyFiles{ReplyID: "r_2", Files: other.Files})
		f.handle(postAnswersCall, func(w http.ResponseWriter, _ *http.Request) {
			if f.called(ackCall) == 0 {
				writeJSON(w, allClosed(answered("1", answer.Files...), answered("2", other.Files...)))
				return
			}
			writeJSON(w, allClosed(answered("2", other.Files...)))
		})
		f.handle("GET /api/v1/responses", func(w http.ResponseWriter, _ *http.Request) {
			if f.called(ackCall) == 0 {
				writeJSON(w, spec.ResponsesOutput{Items: []spec.Response{answer, other}})
				return
			}
			writeJSON(w, spec.ResponsesOutput{Items: []spec.Response{other}})
		})
		if _, errOut, code := h.run(command...); code != spec.ExitOK {
			t.Errorf("%v: exit %d: %s", command, code, errOut)
		}
		wantNoFile(t, command[0], savedNotes(h))
		if got, err := os.ReadFile(filepath.Join(h.cwd, ".cadenza", "responses", "r_2", "notes.txt")); err != nil || string(got) != theNotes {
			t.Errorf("%v: the other reply's file is %q %v", command, got, err)
		}
	}
}

// A file somebody changed since it was saved, and one the command didn't
// write, stay when the answer is taken back.
func TestAChangedFileStaysWhenItsAnswerIsTakenBack(t *testing.T) {
	var h *cliHarness
	h, f, answer := takenBack(t, func(w http.ResponseWriter, r *http.Request) {
		must(t, os.WriteFile(savedNotes(h), []byte("my own words"), 0o600))
		must(t, os.WriteFile(filepath.Join(filepath.Dir(savedNotes(h)), "mine.txt"), []byte(theNotes), 0o600))
		goneReply(w, r)
	})
	f.handle(questionWait, func(w http.ResponseWriter, _ *http.Request) {
		if f.called(questionWait) == 1 {
			writeJSON(w, spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &answer})
			return
		}
		writeJSON(w, spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionDismissed})
	})
	if _, errOut, code := h.run("wait", "q_1"); code != spec.ExitDismissed {
		t.Errorf("exit %d: %s", code, errOut)
	}
	for name, want := range map[string]string{"notes.txt": "my own words", "mine.txt": theNotes} {
		if got, err := os.ReadFile(filepath.Join(filepath.Dir(savedNotes(h)), name)); err != nil || string(got) != want {
			t.Errorf("%s is %q %v, want %q", name, got, err, want)
		}
	}
}
