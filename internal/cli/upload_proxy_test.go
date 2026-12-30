package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// uploadProxy stands in front of a world's file storage and spoils the first uploads.
type uploadProxy struct {
	*httptest.Server
	spoil atomic.Int64
	puts  atomic.Int64
}

func newUploadProxy(t *testing.T, w *world, spoiled http.HandlerFunc) *uploadProxy {
	t.Helper()
	to, err := url.Parse(w.Blobs.URL)
	must(t, err)
	pass, p := httputil.NewSingleHostReverseProxy(to), &uploadProxy{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			p.puts.Add(1)
			if p.spoil.Add(-1) >= 0 {
				spoiled(rw, r)
				return
			}
		}
		pass.ServeHTTP(rw, r)
	}))
	t.Cleanup(p.Close)
	w.Blobs.URL = p.URL
	return p
}

func page(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func cutConnection(afterBody bool) http.HandlerFunc {
	return func(_ http.ResponseWriter, r *http.Request) {
		if afterBody {
			_, _ = io.Copy(io.Discard, r.Body)
		}
		panic(http.ErrAbortHandler)
	}
}

// Only the storage's own answer counts: what a proxy says or cuts off is sent
// again, and the post goes through once with its file.
func TestAnUploadSomethingElseAnsweredIsSentAgain(t *testing.T) {
	for name, spoiled := range map[string]http.HandlerFunc{
		"a page":              page(http.StatusOK, "<!doctype html><title>Sign in</title>"),
		"a line of text":      page(http.StatusCreated, "Service Unavailable"),
		"accepted, not kept":  page(http.StatusAccepted, ""),
		"cut before the body": cutConnection(false),
		"cut after the body":  cutConnection(true),
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.login()
			w.writeFile("shot.bin", []byte("the picture"))
			p := newUploadProxy(t, w, spoiled)
			p.spoil.Store(2)
			var out bytes.Buffer
			a := w.app(&out)
			a.Sleep = func(context.Context, time.Duration) error { return nil }
			if code := a.Run([]string{"post", "shot.bin", "--title", "Shot"}); code != 0 {
				t.Fatalf("exit %d: %s", code, w.stderr.String())
			}
			if n := p.puts.Load(); n != 3 {
				t.Errorf("%d uploads, want two that were spoiled and one that arrived", n)
			}
		})
	}
}

// When a page answers every time, the command says so, and doesn't post.
func TestAnUploadAPageAlwaysAnswersSaysSo(t *testing.T) {
	for name, body := range map[string]string{
		"short":             "<html></html>",
		"after blank lines": strings.Repeat("\n", storageAnswerLimit) + "<html></html>",
	} {
		t.Run(name, func(t *testing.T) { checkPageAnswer(t, body) })
	}
}

func checkPageAnswer(t *testing.T, body string) {
	t.Helper()
	w := newWorld(t)
	w.login()
	w.writeFile("shot.bin", []byte("the picture"))
	p := newUploadProxy(t, w, page(http.StatusOK, body))
	p.spoil.Store(100)
	var out bytes.Buffer
	a := w.app(&out)
	a.Sleep = func(context.Context, time.Duration) error { return nil }
	if code := a.Run([]string{"post", "shot.bin", "--title", "Shot"}); code == 0 {
		t.Fatal("a post without its file went through")
	}
	if said := w.stderr.String(); !strings.Contains(said, "omething other than file storage answered") || p.puts.Load() != 3 {
		t.Errorf("%d uploads: %s", p.puts.Load(), said)
	}
}

func TestStorageAnswersThatCountAsStored(t *testing.T) {
	for status, want := range map[int]bool{200: true, 201: true, 204: true, 202: false, 203: false, 206: false, 304: false} {
		if stored(status, []byte("\n"), nil) != want {
			t.Errorf("%d without a body: want %v", status, want)
		}
		if stored(status, []byte("<html>"), nil) || stored(status, nil, io.ErrUnexpectedEOF) {
			t.Errorf("%d with a page, or half an answer, counts as stored", status)
		}
	}
}

func TestStorageAnswerMustFitTheReadLimit(t *testing.T) {
	if stored(http.StatusOK, bytes.Repeat([]byte(" "), storageAnswerLimit+1), nil) {
		t.Fatal("a partial answer counts as stored")
	}
}
