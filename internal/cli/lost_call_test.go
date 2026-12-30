package cli

import (
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// loseAnswer answers nothing: the server did the work and the connection broke.
func loseAnswer(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

const goodNote = `{"body":"a"}`

func TestALostAnswerSaysWhatToDoNext(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.16", Features: []string{spec.FeatureMemberAgents, spec.FeatureDrawings, spec.FeatureQuestions}})
	changes := filepath.Join(t.TempDir(), "a.json")
	if err := os.WriteFile(changes, []byte(`{"remove":["a"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	const again = "it may have been stored: run the same command again, "
	for _, c := range []struct {
		route string
		args  []string
		want  string
	}{
		{"POST /api/v1/posts", []string{"post", "--title", "T", "--template", "note", "--data", goodNote}, again + "it is posted once"},
		{"POST /api/v1/questions", []string{"ask", "Go?", "--why", "w", "--if-yes", "y", "--if-no", "n"}, "it may have been stored: older servers reuse only open questions; check `cadenza inbox --no-ack` before retrying. On newer servers the same ask keeps its id until you pick up the answer"},
		{"POST /api/v1/replies/r_1/agent-reply", []string{"reply", "r_1", "ok"}, again + "it is stored once"},
		{"POST /api/v1/threads/t_1/archive", []string{"archive", "t_1"}, again + "it is stored once"},
		// A comment sent again is a second comment, and a drawing has moved on.
		{"POST /api/v1/shared-artifacts/t_1/comments", []string{"comment", "t_1", "hi"}, "it may have been stored: look with `cadenza trace` before you run it again"},
		{"POST /api/v1/artifacts/t_1/draw", []string{"draw", "t_1", "1", changes}, "it may have been stored: run `cadenza open t_1` to see whether it is there before you run it again"},
	} {
		f.handle(c.route, loseAnswer)
		r := f.run("", c.args...)
		if f.called(c.route) == 0 {
			t.Errorf("%s never reached %s: %s", c.args[0], c.route, r.errOut.String())
			continue
		}
		if r.code != spec.ExitUnreachable || !strings.Contains(r.errOut.String(), c.want) {
			t.Errorf("%s: exit %d %s\nwant %q", c.args[0], r.code, r.errOut.String(), c.want)
		}
	}
}

// A proxy that gives up on the server doesn't know what it did either.
func TestAProxysErrorSaysThePostMayBeStored(t *testing.T) {
	f := newFakeAPI(t)
	f.handle("POST /api/v1/posts", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusGatewayTimeout) })
	r := f.run("", "post", "--title", "T", "--template", "note", "--data", goodNote)
	if !strings.Contains(r.errOut.String(), "it may have been stored: run the same command again, it is posted once") {
		t.Fatal(r.errOut.String())
	}
}

// A server whose database went away while it stored a post doesn't know
// whether it is there; one that refused it before knows that it isn't.
func TestAServerWithoutItsDatabaseSaysWhatBecameOfThePost(t *testing.T) {
	f := newFakeAPI(t)
	for reason, may := range map[string]bool{kernel.ReasonDatabaseAwayUnsure: true, kernel.ReasonDatabaseAway: false} {
		f.handle("POST /api/v1/posts", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"kind":"unavailable","message":"the database is away","fix":"try again shortly","reason":"` + reason + `"}}`))
		})
		r := f.run("", "post", "--title", "T", "--template", "note", "--data", goodNote)
		if s := r.errOut.String(); r.code != spec.ExitUnreachable || !strings.Contains(s, "the database is away") ||
			strings.Contains(s, "run the same command again, it is posted once") != may || strings.Contains(s, "try again shortly") == may {
			t.Errorf("%s: exit %d %s", reason, r.code, s)
		}
	}
}

func TestACallThatNeverLeftSaysSo(t *testing.T) {
	f := newFakeAPI(t)
	f.srv.Close()
	r := f.run("", "post", "--title", "T", "--template", "note", "--data", goodNote)
	if s := r.errOut.String(); !strings.Contains(s, "nothing was sent") || strings.Contains(s, "may have been stored") {
		t.Fatal(s)
	}
}

func TestALostAnswerOverMCPSpeaksOfCalls(t *testing.T) {
	f := newFakeAPI(t)
	f.handle("POST /api/v1/posts", loseAnswer)
	_, err := mcpOf(t, f).Show(t.Context(), mcptools.ShowArgs{Title: "T", Template: "note", Data: map[string]any{"body": "a"}})
	if s := toolError(t, err); !strings.Contains(s, "it may have been stored: make the same call again, it is posted once") {
		t.Fatal(s)
	}
}

// mcpOf is the local MCP server's backend, paired with f.
func mcpOf(t *testing.T, f *fakeAPI) *localBackend {
	h := newCLIHarness(t)
	h.pair(f.srv.URL)
	return &localBackend{a: h.app(io.Discard, io.Discard), f: &flags{values: map[string][]string{}, bools: map[string]bool{}}}
}

// toolError is err as an MCP agent reads it.
func toolError(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("no error")
	}
	text, ok := mcptools.Result(nil, err).Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatal("no text")
	}
	return text.Text
}

// A proxy that answers in the server's place may have passed the call on: the
// agent hears so, and what to look at when it stays that way.
func TestAnAnswerThatIsNotTheServersSaysTheCallMayBeStored(t *testing.T) {
	pages := map[string]http.HandlerFunc{"nothing": func(http.ResponseWriter, *http.Request) {},
		"a line of text": func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "Service Unavailable") }}
	maps.Copy(pages, foreignPages)
	const again = "it may have been stored: run the same command again, "
	for name, page := range pages {
		for _, c := range []struct {
			route string
			args  []string
			want  string
		}{
			{"POST /api/v1/posts", []string{"post", "--title", "T", "--template", "note", "--data", goodNote}, again + "it is posted once"},
			{"POST /api/v1/questions", []string{"ask", "Go?", "--why", "w", "--if-yes", "y", "--if-no", "n"}, "it may have been stored: older servers reuse only open questions; check `cadenza inbox --no-ack` before retrying. On newer servers the same ask keeps its id until you pick up the answer"},
			{"POST /api/v1/replies/r_1/agent-reply", []string{"reply", "r_1", "ok"}, again + "it is stored once"},
			{"GET /api/v1/threads", []string{"artifacts"}, ""},
		} {
			h, f := newCLIHarness(t), newFakeAPI(t)
			h.pair(f.srv.URL)
			f.answer("GET /api/v1/version", spec.Version{Server: "0.3.23", Features: []string{spec.FeatureQuestions}})
			f.handle(c.route, page)
			errOut, code := h.runLikeInstalled(c.args...)
			if f.called(c.route) != 1 || code != spec.ExitUnreachable && code != spec.ExitError {
				t.Errorf("%s, %s: exit %d after %d calls: %s", name, c.args[0], code, f.called(c.route), errOut)
			}
			if !strings.Contains(errOut, c.want) || c.want == "" && strings.Contains(errOut, "stored") || !strings.Contains(errOut, "check that "+f.srv.URL+" is a Cadenza server") {
				t.Errorf("%s, %s: %s", name, c.args[0], errOut)
			}
		}
	}
}
