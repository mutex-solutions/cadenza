package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Where the line to the server is cut in one call.
const (
	cutBefore      = "before the request"
	cutInRequest   = "in the middle of the request"
	cutBeforeReply = "after the server's work, before its reply"
	cutInReply     = "in the middle of the reply"
)

var cutSteps = []string{cutBefore, cutInRequest, cutBeforeReply, cutInReply}

const always = 1 << 30

// cutLine stands between the CLI and the world's server, and cuts the calls to
// route at step as often as left says.
type cutLine struct {
	srv *httptest.Server
	to  string

	mu    sync.Mutex
	route string
	step  string
	left  int
	onCut func()
}

func (l *cutLine) cut(route, step string, times int, onCut func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.route, l.step, l.left, l.onCut = route, step, times, onCut
}

func (l *cutLine) heal() { l.cut("", "", 0, nil) }

func (l *cutLine) take(route string) (string, func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if route != l.route || l.left == 0 {
		return "", nil
	}
	l.left--
	return l.step, l.onCut
}

// brokenOff is half of a request, after which the line is gone.
type brokenOff struct{}

func (brokenOff) Read([]byte) (int, error) { return 0, errors.New("the line was cut") }

func (l *cutLine) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	step, onCut := l.take(r.Method + " " + r.URL.Path)
	cut := func() {
		if onCut != nil {
			onCut()
		}
		panic(http.ErrAbortHandler)
	}
	if step == cutBefore {
		cut()
	}
	var sent io.Reader = bytes.NewReader(body)
	if step == cutInRequest {
		sent = io.MultiReader(bytes.NewReader(body[:len(body)/2]), brokenOff{})
	}
	req, _ := http.NewRequestWithContext(r.Context(), r.Method, l.to+r.URL.RequestURI(), sent) //nolint:gosec // the test's own server
	req.Header, req.ContentLength = r.Header.Clone(), int64(len(body))
	res, err := http.DefaultClient.Do(req) //nolint:gosec // the test's own server
	if err != nil || step == cutInRequest {
		cut()
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(res.Body)
	if step == cutBeforeReply {
		cut()
	}
	for k, v := range res.Header {
		rw.Header()[k] = v
	}
	rw.Header().Set("Content-Length", fmt.Sprint(len(answer)))
	rw.WriteHeader(res.StatusCode)
	if step == cutInReply {
		_, _ = rw.Write(answer[:len(answer)/2])
		_ = http.NewResponseController(rw).Flush()
		cut()
	}
	_, _ = rw.Write(answer)
}

// cutWorld is a world whose CLI is paired through a line that can be cut.
func cutWorld(t *testing.T) (*world, *cutLine) {
	w := newWorld(t)
	l := &cutLine{to: w.srv.URL}
	l.srv = httptest.NewServer(l)
	t.Cleanup(l.srv.Close)
	w.mustRun("login", l.srv.URL)
	w.stderr.Reset() // or each pause approves the pairing again
	return w, l
}

// askTwo is a post with two questions, the first of which is answered "go ahead".
func (w *world) askTwo(t *testing.T) (post string, qs []string, reply string) {
	t.Helper()
	_, post, ids := w.postAsking(2)
	for _, q := range ids {
		qs = append(qs, q.(string))
	}
	return post, qs, w.answerText(t, qs[0], "go ahead")
}

func (w *world) answerText(t *testing.T, question, text string) string {
	t.Helper()
	out, err := w.Library.Answer(t.Context(), w.owner, question, library.AnswerInput{Text: text})
	must(t, err)
	return out.ReplyID
}

// mcpText is what a tool of a running `cadenza mcp` answers, errors too.
func mcpText(t *testing.T, cs *mcp.ClientSession, name string, args any) string {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	must(t, err)
	return res.Content[0].(*mcp.TextContent).Text
}

// pickUps are the ways an agent gets answers.
var pickUps = map[string]func(t *testing.T, w *world, post, question string) string{
	"inbox": func(_ *testing.T, w *world, _, _ string) string { out, _ := w.run("inbox"); return out },
	"wait on a question": func(_ *testing.T, w *world, _, q string) string {
		out, _ := w.run("wait", q)
		return out
	},
	"wait on a post": func(_ *testing.T, w *world, post, _ string) string {
		out, _ := w.run("wait", post, "--timeout", "1s")
		return out
	},
	"MCP inbox": func(t *testing.T, w *world, _, _ string) string {
		cs, _ := w.mcpClient("test")
		return mcpText(t, cs, "inbox", nil)
	},
	"MCP wait": func(t *testing.T, w *world, _, q string) string {
		cs, _ := w.mcpClient("test")
		return mcpText(t, cs, "wait", map[string]any{"question_id": q, "seconds": 5})
	},
}

// The line is cut once while an answer is picked up: the same command still
// gives it, and the inbox doesn't repeat it.
func TestAnAnswerComesOnceWhenThePickUpIsCut(t *testing.T) {
	for name, get := range pickUps {
		for _, step := range cutSteps {
			t.Run(name+"/"+step, func(t *testing.T) {
				t.Parallel()
				w, l := cutWorld(t)
				post, qs, _ := w.askTwo(t)
				l.cut(ackCall, step, 1, nil)
				if got := get(t, w, post, qs[0]); strings.Count(got, "go ahead") != 1 {
					t.Errorf("the cut command gives %s\n%s", got, w.stderr.String())
				}
				if got, _ := w.run("inbox"); strings.Contains(got, "go ahead") {
					t.Errorf("the next inbox repeats it: %s", got)
				}
			})
		}
	}
}

// Opening an artifact takes nothing from the agent: it says that the server is
// away, or gives the artifact, and opening it again gives it.
func TestOpeningWhileTheLineIsCut(t *testing.T) {
	for _, step := range cutSteps {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			w, l := cutWorld(t)
			w.writeFile("a.html", []byte("<p>x"))
			id := w.mustRun("post", "--title", "Shown", "a.html")["thread"].(string)
			cs, _ := w.mcpClient("test")
			l.cut(ackCall, step, 1, nil)
			if got := mcpText(t, cs, "open", map[string]any{"artifact": id}); !strings.Contains(got, `"readable"`) {
				t.Errorf("over MCP: %s", got)
			}
			l.cut(ackCall, step, 1, nil)
			if got, code := w.run("open", id); code != 0 || !strings.Contains(got, `"readable"`) {
				t.Errorf("exit %d: %s", code, got)
			}
			l.cut(ackCall, step, always, nil)
			if _, code := w.run("open", id); code != spec.ExitUnreachable {
				t.Errorf("exit %d", code)
			}
			l.heal()
			if got, code := w.run("open", id); code != 0 || !strings.Contains(got, `"readable"`) {
				t.Errorf("again: exit %d: %s", code, got)
			}
		})
	}
}
