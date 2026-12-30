package cli

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const testLimit = 1 << 20

// bigAnswer is a server whose answer r_1 has the notes, a clip that comes as
// serve says and a second copy of the notes. size is the clip's, as the
// server knows it.
func bigAnswer(t *testing.T, size int64, serve http.HandlerFunc) (*cliHarness, *fakeAPI) {
	t.Helper()
	h, f := newCLIHarness(t), newFakeAPI(t)
	h.fileLimit = testLimit
	h.pair(f.srv.URL)
	clip := spec.ResponseFile{FileRef: media.FileRef{SHA256: shaOf("clip"), Size: size, Type: media.TypeMP4, Name: "clip.mp4"}, URL: f.srv.URL + "/clip"}
	answer := spec.Response{ID: "r_1", Text: "see the clip", Files: []spec.ResponseFile{notesFile(f.srv.URL), clip, notesFile(f.srv.URL)}}
	f.answer(questionWait, spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &answer})
	f.answer(postAnswersCall, allClosed(answered("1", answer.Files...)))
	f.answer("GET /api/v1/responses", spec.ResponsesOutput{Items: []spec.Response{answer}})
	f.handle("GET /notes", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, theNotes) })
	f.handle("GET /clip", serve)
	f.answer(ackCall, map[string]bool{"ok": true})
	return h, f
}

func declared(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Length", "3145728")
	w.WriteHeader(http.StatusOK)
}

func streamed(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush()
	_, _ = io.WriteString(w, strings.Repeat("x", testLimit+1))
}

// An answer with a file that is larger than any file may be is not picked up:
// the command ends at once, says which file it is, how large and what helps,
// and keeps the answer's other files.
func TestAnAnswerWithATooLargeFileIsNotPickedUp(t *testing.T) {
	const human, proxy = "ask your human to send a smaller file", "check that no proxy answers in place of"
	for name, c := range map[string]struct {
		size      int64
		serve     http.HandlerFunc
		says, fix string
		downloads int
	}{
		"the link says its size":          {0, declared, "clip.mp4 is 3 MB, more than the 1 MB", human, 1},
		"its size shows while it comes":   {0, streamed, "clip.mp4 is more than 1 MB", human, 1},
		"the server says its size":        {2*testLimit + 1, streamed, "clip.mp4 is 3 MB, more than the 1 MB", human, 0},
		"something larger comes":          {4, declared, "clip.mp4 is 3 MB, more than the 1 MB", proxy, 1},
		"something larger comes streamed": {4, streamed, "clip.mp4 is more than 1 MB", proxy, 1},
	} {
		for _, command := range []string{"wait q_1", "wait p_1", "inbox", "MCP wait q_1", "MCP wait p_1", "MCP inbox"} {
			t.Run(name+"/"+command, func(t *testing.T) {
				h, f := bigAnswer(t, c.size, c.serve)
				said := refusedBy(t, h, command)
				if !strings.Contains(said, c.says) || !strings.Contains(said, c.fix) {
					t.Errorf("said %q, want %q and %q", said, c.says, c.fix)
				}
				if n := f.called(ackCall); n != 0 {
					t.Errorf("picked up %d times", n)
				}
				if n := f.called("GET /clip"); n != c.downloads || len(h.sleeps) != 0 {
					t.Errorf("downloaded %d times with %d pauses, want %d and none", n, len(h.sleeps), c.downloads)
				}
				dir := filepath.Dir(savedNotes(h))
				for _, file := range []string{"notes.txt", "notes-2.txt"} {
					if got, err := os.ReadFile(filepath.Join(dir, file)); err != nil || string(got) != theNotes {
						t.Errorf("%s is %q %v", file, got, err)
					}
				}
				if kept, err := os.ReadDir(dir); err != nil || len(kept) != 2 {
					t.Errorf("kept %v %v", kept, err)
				}
			})
		}
	}
}

// refusedBy runs command, which must fail and print nothing, and returns what
// the agent hears.
func refusedBy(t *testing.T, h *cliHarness, command string) string {
	t.Helper()
	if id, ok := strings.CutPrefix(command, "MCP wait "); ok {
		_, err := h.mcpBackend().Wait(t.Context(), id, mcptools.MaxWait, nil)
		return heard(t, err)
	}
	if command == "MCP inbox" {
		_, err := h.mcpBackend().Responses(t.Context(), nil)
		return heard(t, err)
	}
	out, errOut, code := h.run(strings.Fields(command)...)
	if code != spec.ExitError || out != "" {
		t.Errorf("exit %d, printed %q", code, out)
	}
	return errOut
}

// heard is what an agent hears of err.
func heard(t *testing.T, err error) string {
	t.Helper()
	ke, ok := errors.AsType[*kernel.Error](err)
	if !ok {
		t.Fatalf("no refusal: %v", err)
	}
	return ke.Msg + " " + ke.Fix
}

// A too large file ends the command also when another file of the answer could
// be asked for again: that would bring the large one again too.
func TestATooLargeFileIsNotAskedForAgainWithTheOthers(t *testing.T) {
	for _, command := range []string{"wait q_1", "wait p_1", "inbox"} {
		h, f := bigAnswer(t, 0, streamed)
		f.handle("GET /notes", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, signInPage) })
		_, errOut, code := h.run(strings.Fields(command)...)
		if code != spec.ExitError || !strings.Contains(errOut, "clip.mp4 is more than 1 MB") {
			t.Errorf("%s: exit %d: %s", command, code, errOut)
		}
		if f.called("GET /clip") != 1 || f.called(ackCall) != 0 {
			t.Errorf("%s: downloaded %d times, picked up %d times", command, f.called("GET /clip"), f.called(ackCall))
		}
	}
}

// Once the answer comes with a file that fits, the same command picks it up.
func TestAnAnswerIsPickedUpOnceItsFileFits(t *testing.T) {
	for command, exit := range map[string]int{"wait q_1": spec.ExitAnswered, "wait p_1": spec.ExitAnswered, "inbox": spec.ExitOK} {
		h, f := bigAnswer(t, 4, declared)
		if _, _, code := h.run(strings.Fields(command)...); code != spec.ExitError {
			t.Errorf("%s: exit %d", command, code)
		}
		f.handle("GET /clip", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "clip") })
		if _, errOut, code := h.run(strings.Fields(command)...); code != exit || f.called(ackCall) != 1 {
			t.Errorf("%s: exit %d after %d pick-ups: %s", command, code, f.called(ackCall), errOut)
		}
	}
}
