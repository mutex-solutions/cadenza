package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// proxyBodies are what a proxy may answer with 200 while the server restarts.
var proxyBodies = map[string]string{
	"nothing":             "",
	"a line of text":      "Service Unavailable",
	"JSON":                `{"error":"bad gateway"}`,
	"XHTML":               `<?xml version="1.0"?><html><body>Sign in</body></html>`,
	"a page that forward": `<meta http-equiv="refresh" content="0;url=/login">`,
	"a sign-in page":      signInPage,
	"half of the file":    "the no",
}

// fileProxy stands in front of f and answers the first call of path with body.
func fileProxy(t *testing.T, f *fakeAPI, path, body string) *httptest.Server {
	t.Helper()
	to, err := url.Parse(f.srv.URL)
	must(t, err)
	pass := httputil.NewSingleHostReverseProxy(to)
	answered := false
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == path && !answered {
			answered = true
			_, _ = io.WriteString(w, body)
			return
		}
		pass.ServeHTTP(w, r)
	}))
	t.Cleanup(p.Close)
	return p
}

func shaOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

const theNotes = "the notes"

func notesFile(at string) spec.ResponseFile {
	return spec.ResponseFile{FileRef: media.FileRef{SHA256: shaOf(theNotes), Type: "text/plain", Name: "notes.txt"}, URL: at + "/notes"}
}

func savedNotes(h *cliHarness) string {
	return filepath.Join(h.cwd, ".cadenza", "responses", "r_1", "notes.txt")
}

// Whatever a proxy answers in place of a file is not that file: a wait asks
// again, the other commands keep nothing, and none picks the answer up before
// the file is there.
func TestWhatAProxyAnswersIsNotSavedAsTheFile(t *testing.T) {
	const filesCall = "GET /api/v1/replies/r_1/files"
	for name, body := range proxyBodies {
		for _, command := range []string{"wait q_1", "wait p_1", "inbox", "files r_1", "MCP wait", "MCP inbox"} {
			t.Run(name+"/"+command, func(t *testing.T) {
				h, f := newCLIHarness(t), newFakeAPI(t)
				p := fileProxy(t, f, "/notes", body)
				h.pair(p.URL)
				answer := spec.Response{ID: "r_1", Text: "see the file", Files: []spec.ResponseFile{notesFile(p.URL)}}
				f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &answer})
				f.answer(postAnswersCall, allClosed(answered("1", answer.Files...)))
				f.answer("GET /api/v1/responses", spec.ResponsesOutput{Items: []spec.Response{answer}})
				f.answer(filesCall, spec.ReplyFiles{ReplyID: "r_1", Files: answer.Files})
				f.handle("GET /notes", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, theNotes) })
				f.handle(ackCall, func(w http.ResponseWriter, _ *http.Request) {
					if got, err := os.ReadFile(savedNotes(h)); err != nil || string(got) != theNotes {
						t.Errorf("picked up with %q %v", got, err)
					}
					_, _ = io.WriteString(w, `{"ok":true}`)
				})
				run := func() error {
					switch command {
					case "MCP wait":
						_, err := h.mcpBackend().Wait(t.Context(), "q_1", mcptools.MaxWait, nil)
						return err
					case "MCP inbox":
						_, err := h.mcpBackend().Responses(t.Context(), nil)
						return err
					}
					if _, errOut, code := h.run(strings.Fields(command)...); code != 0 {
						return fmt.Errorf("exit %d: %s", code, errOut)
					}
					return nil
				}
				err := run()
				if !strings.Contains(command, "wait") {
					if err == nil {
						t.Error("said that it has the file")
					}
					if got, err := os.ReadFile(savedNotes(h)); !os.IsNotExist(err) {
						t.Errorf("kept %q %v", got, err)
					}
					if n := f.called(ackCall); n != 0 {
						t.Errorf("picked up %d times", n)
					}
					err = run()
				}
				if err != nil {
					t.Error(err)
				}
				if got, err := os.ReadFile(savedNotes(h)); err != nil || string(got) != theNotes {
					t.Errorf("saved %q %v", got, err)
				}
			})
		}
	}
}

// open keeps the file it saved before when a proxy answers in its place, and
// doesn't say that the version was seen.
func TestWhatAProxyAnswersIsNotSavedAsAnArtifactsFile(t *testing.T) {
	for name, body := range proxyBodies {
		h, f := newCLIHarness(t), newFakeAPI(t)
		readable(f)
		p := fileProxy(t, f, "/through/"+shaA, body)
		h.pair(p.URL)
		f.answer("GET /api/v1/files/"+shaA, spec.FileURL{URL: p.URL + "/through/" + shaA})
		f.handle("GET /through/"+shaA, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, bytesA) })
		saved := filepath.Join(h.cwd, ".cadenza", "artifacts", openID, "rules.md")
		must(t, os.MkdirAll(filepath.Dir(saved), 0o700))
		must(t, os.WriteFile(saved, []byte("saved before"), 0o600))
		if _, errOut, code := h.run("open", openID); code != spec.ExitUnreachable || f.called(ackCall) != 0 {
			t.Errorf("%s: exit %d after %d pick-ups: %s", name, code, f.called(ackCall), errOut)
		}
		if got, err := os.ReadFile(saved); err != nil || string(got) != "saved before" {
			t.Errorf("%s: %q %v", name, got, err)
		}
		next := filepath.Join(filepath.Dir(saved), "rules-2.md")
		wantNoFile(t, name, next)
		if _, errOut, code := h.run("open", openID); code != spec.ExitOK || f.called(ackCall) != 1 {
			t.Errorf("%s: open again: exit %d after %d pick-ups: %s", name, code, f.called(ackCall), errOut)
		}
		if got, err := os.ReadFile(saved); err != nil || string(got) != "saved before" {
			t.Errorf("%s: earlier file after retry: %q %v", name, got, err)
		}
		if got, err := os.ReadFile(next); err != nil || string(got) != bytesA {
			t.Errorf("%s: saved %q %v", name, got, err)
		}
	}
}

// A server that names no hash is taken at its word.
func TestAFileWithoutAHashIsSaved(t *testing.T) {
	h, f := newCLIHarness(t), newFakeAPI(t)
	h.pair(f.srv.URL)
	file := notesFile(f.srv.URL)
	file.SHA256 = ""
	f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered,
		Answer: &spec.Response{ID: "r_1", Files: []spec.ResponseFile{file}}})
	f.handle("GET /notes", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "something") })
	f.answer(ackCall, map[string]bool{"ok": true})
	if _, errOut, code := h.run("wait", "q_1"); code != spec.ExitAnswered || f.called(ackCall) != 1 {
		t.Errorf("exit %d after %d pick-ups: %s", code, f.called(ackCall), errOut)
	}
	if got, err := os.ReadFile(savedNotes(h)); err != nil || !bytes.Equal(got, []byte("something")) {
		t.Errorf("saved %q %v", got, err)
	}
}
