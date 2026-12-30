package cli

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestTakenBackReplyKeepsEarlierCopies(t *testing.T) {
	for _, mode := range []string{"wait", "inbox", "partial", "post retry"} {
		t.Run(mode, func(t *testing.T) {
			const server = "https://files.test"
			a := &App{Cwd: t.TempDir()}
			c := client{a: a, server: server, capabilities: &spec.Version{Features: []string{spec.FeatureReplyFiles}}}
			reply := func(names ...string) spec.Response {
				r := spec.Response{ID: "r_1"}
				for _, name := range names {
					f := notesFile(server)
					f.Name, f.URL = name, server+"/"+name
					r.Files = append(r.Files, f)
				}
				return r
			}
			answer := reply("mine.txt", "previous.txt", "other.txt", "last.txt")
			partial := mode == "partial" || mode == "post retry"
			a.HTTP = withdrawnReplyHTTP(&answer, &partial)
			previous := reply("previous.txt")
			must(t, c.saveResponseFiles(t.Context(), &previous))
			dir := filepath.Dir(a.abs(previous.Files[0].Path))
			path := func(name string) string { return filepath.Join(dir, name) }
			must(t, os.Rename(path("previous.txt"), path("previous-3.txt")))
			must(t, os.WriteFile(path("mine.txt"), []byte(theNotes), 0600))
			must(t, os.WriteFile(path("other.txt"), []byte("different"), 0600))
			switch mode {
			case "wait":
				out, err := c.waitAnswer(t.Context(), "q_1", 0, false)
				if err != nil || out.Status != spec.QuestionOpen {
					t.Fatalf("wait: %s, %v", out.Status, err)
				}
			case "inbox":
				if _, err := c.readInbox(t.Context(), true); !errors.Is(err, errTakenBack) {
					t.Fatalf("inbox: %v", err)
				}
			case "partial", "post retry":
				var got pickedUp
				if err := got.save(t.Context(), &c, &answer); !kernel.Is(err, kernel.KindUnavailable) {
					t.Fatalf("partial download: %v", err)
				}
				checkDownloadBytes(t, path("other-2.txt"), theNotes)
				if mode == "partial" {
					got.dropUnless(t.Context(), &c, nil)
				} else {
					partial = false
					again := reply("mine.txt", "previous.txt", "other.txt", "last.txt")
					must(t, got.save(t.Context(), &c, &again))
					checkDownloadBytes(t, path("last.txt"), theNotes)
					c.dropTakenBack(t.Context(), spec.PostAnswers{}, map[string]*pickedUp{again.ID: &got})
				}
			}
			checkDownloadBytes(t, path("mine.txt"), theNotes)
			checkDownloadBytes(t, path("previous-3.txt"), theNotes)
			checkDownloadBytes(t, path("other.txt"), "different")
			wantNoFile(t, mode, path("other-2.txt"))
			wantNoFile(t, mode, path("last.txt"))
		})
	}
}

func withdrawnReplyHTTP(answer *spec.Response, partial *bool) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch r.Method + " " + r.URL.Path {
		case questionWait:
			writeJSON(w, spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: answer})
		case "GET /api/v1/responses":
			writeJSON(w, spec.ResponsesOutput{Items: []spec.Response{*answer}})
		case filesOfOne, ackCall:
			goneReply(w, r)
		default:
			if *partial && r.URL.Path == "/last.txt" {
				w.WriteHeader(http.StatusServiceUnavailable)
			} else {
				_, _ = io.WriteString(w, theNotes)
			}
		}
		return w.Result(), nil
	})}
}
