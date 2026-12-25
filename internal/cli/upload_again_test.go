package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// overwritten lets each upload of a file through, and right after it the next
// session's work on the same file, as when agents post at the same moment.
type overwritten struct {
	http.RoundTripper
	mu   sync.Mutex
	then []func()
	puts int
}

func (o *overwritten) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := o.RoundTripper.RoundTrip(r)
	if r.Method != http.MethodPut {
		return res, err
	}
	o.mu.Lock()
	o.puts++
	var next func()
	if len(o.then) > 0 {
		next, o.then = o.then[0], o.then[1:]
	}
	o.mu.Unlock()
	if next != nil {
		next()
	}
	return res, err
}

// Another session uploads and posts the same picture between this one's upload
// and its post: the post goes through, with the picture uploaded once more.
func TestPostSurvivesTheSamePictureFromAnotherAgent(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.mustRun("status")
	// With this level a session can't use what the other one posted.
	if _, err := w.Permission.SetLevel(context.Background(), w.owner, int(permissiondomain.LevelOwnWork)); err != nil {
		t.Fatal(err)
	}
	w.writeFile("same.bin", []byte("the same picture"))
	session := func(id string, tr http.RoundTripper) (string, int) {
		var out bytes.Buffer
		a := w.app(&out)
		a.Getenv = func(k string) string {
			if k == "CLAUDE_CODE_SESSION_ID" {
				return id
			}
			return w.env[k]
		}
		a.HTTP = &http.Client{Transport: tr}
		code := a.Run([]string{"post", "same.bin", "--title", "From " + id})
		return out.String(), code
	}
	tr := &overwritten{RoundTripper: http.DefaultTransport}
	tr.then = []func(){func() {
		if out, code := session("sess-2", http.DefaultTransport); code != 0 {
			t.Errorf("the other agent's post: %d %s", code, out)
		}
	}}
	if out, code := session("sess-1", tr); code != 0 {
		t.Fatalf("post: %d %s\n%s", code, out, w.stderr.String())
	}
	if tr.puts != 2 {
		t.Fatalf("%d uploads, want the first and one more", tr.puts)
	}
}

// A post that stays refused is not tried for ever: its file is uploaded once
// and then four times more.
func TestPostGivesUpWhenTheUploadNeverShows(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("lost.bin", []byte("never arrives"))
	puts := 0
	lost := roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPut {
			puts++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		}
		return http.DefaultTransport.RoundTrip(r)
	})
	var out bytes.Buffer
	a := w.app(&out)
	a.HTTP = &http.Client{Transport: lost}
	if code := a.Run([]string{"post", "lost.bin", "--title", "Lost"}); code == 0 {
		t.Fatalf("a post without its file went through: %s", out.String())
	}
	if puts != 5 {
		t.Fatalf("%d uploads, want the first and four more", puts)
	}
	if !strings.Contains(w.stderr.String()+out.String(), "is not uploaded") {
		t.Fatalf("the error should say what is missing: %s", w.stderr.String())
	}
}
