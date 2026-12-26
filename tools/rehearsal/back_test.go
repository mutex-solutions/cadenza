package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// program stands in for a release's server: it writes each command and the
// site it ran on to log. After "open-links close" the page /p/closed is gone.
const program = `#!/bin/sh
echo "$(basename "$0") $1 $([ "$1" = open-links ] && echo "$2 ")$(basename "$HOME")" >> '%s'
case "$1 $2" in
  serve*) exec '%s' answer ;;
  *close) touch "$HOME/data/closed" ;;
  *check) [ -e "$HOME/data/closed" ] || { echo '{"links":[{"id":"c"}],"accounts":[]}'; exit; } ;;
esac
echo '{"links":[],"accounts":[]}'
`

// answerLinks is the server of program, until it is told to stop.
func answerLinks() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	s := http.Server{Addr: os.Getenv("CADENZA_ADDR"), ReadHeaderTimeout: time.Minute, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := os.Stat(filepath.Join(os.Getenv("CADENZA_DATA_DIR"), "closed")); err == nil && r.URL.Path == "/p/closed" { //nolint:gosec // the test's own folder
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, "its text")
	})}
	go func() { fmt.Println(s.ListenAndServe()) }()
	<-ctx.Done()
}

// The restored server starts only after what was closed is closed again. What
// it would show without that is looked at in a copy.
func TestGoingBackClosesLinksBeforeTheServerStarts(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	port, _, err := freePorts()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	for _, name := range []string{"old", "new"} {
		if err := os.WriteFile(filepath.Join(dir, name), fmt.Appendf(nil, program, log, self), 0o700); err != nil { //nolint:gosec // a program must be executable
			t.Fatal(err)
		}
	}
	s := site{name: "used", dir: filepath.Join(dir, "used")}
	if err := os.MkdirAll(s.data(), 0o700); err != nil {
		t.Fatal(err)
	}
	h := host{port: port, dumps: t.TempDir()}
	closed, kept := publicLink{url: "/p/closed", text: "its text", live: true}, publicLink{url: "/p/kept", text: "its text", live: true}
	r := &run{client: newClient(h.url(), newReport(io.Discard), "v0.3.6"), host: h, closed: []publicLink{closed}, links: []publicLink{closed, kept}}
	r.oldServer, r.newServer = filepath.Join(dir, "old"), filepath.Join(dir, "new")
	r.goBack(t.Context(), before{archive: "backup"}, s)
	for _, p := range r.report.problems {
		if strings.Contains(p, "link") || strings.Contains(p, "release") {
			t.Error(p)
		}
	}
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	want := `new open-links save used
old restore used
old serve rehearsal_open
new open-links check used
new open-links close used
new open-links check used
old serve used
`
	if string(got) != want {
		t.Errorf("the steps were\n%s\nwant\n%s", got, want)
	}
}

type answer struct {
	status int
	body   string
}

func (a answer) RoundTrip(*http.Request) (*http.Response, error) {
	if a.status == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	return &http.Response{StatusCode: a.status, Body: io.NopCloser(strings.NewReader(a.body))}, nil
}

// Only a page that says it is gone counts as closed, and only one that shows
// its text as open.
func TestALinkIsClosedOnlyWhenItSaysSo(t *testing.T) {
	links := []publicLink{{url: "/p/x", text: "its text"}}
	for _, c := range []struct {
		answer
		closed, open int
	}{
		{answer{404, "Nothing here"}, 1, 0}, {answer{404, "its text"}, 0, 0}, {answer{500, "server error"}, 0, 0},
		{answer{0, ""}, 0, 0}, {answer{200, "its text"}, 0, 1}, {answer{200, "Sign in"}, 0, 0}, {answer{500, "its text"}, 0, 0},
	} {
		r := &run{client: newClient("https://rehearsal.test", newReport(io.Discard), "v0.3.6")}
		r.http.Transport = c.answer
		if closed, open := r.answering(t.Context(), links, http.StatusNotFound), r.showing(t.Context(), links); closed != c.closed || open != c.open {
			t.Errorf("%d %q: %d closed and %d open, want %d and %d", c.status, c.body, closed, open, c.closed, c.open)
		}
	}
}
