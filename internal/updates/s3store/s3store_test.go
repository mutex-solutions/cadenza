package s3store

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/updates"
)

// fakeBucket answers path-style GET, HEAD and PUT for one bucket.
type fakeBucket struct {
	mu      sync.Mutex
	objects map[string]string
	types   map[string]string
}

func (f *fakeBucket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key, ok := strings.CutPrefix(r.URL.Path, "/updates/")
	if !ok || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	switch r.Method {
	case http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		f.objects[key], f.types[key] = string(b), r.Header.Get("Content-Type")
	case http.MethodGet, http.MethodHead:
		body, found := f.objects[key]
		if !found {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusNotFound)
			if r.Method == http.MethodGet {
				io.WriteString(w, `<Error><Code>NoSuchKey</Code></Error>`)
			}
			return
		}
		w.Header().Set("Content-Type", f.types[key])
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if r.Method == http.MethodGet {
			io.WriteString(w, body)
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	fake := &fakeBucket{objects: map[string]string{}, types: map[string]string{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	s, err := New(Config{Endpoint: srv.URL, Bucket: "updates", AccessKey: "id", SecretKey: "secret", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if ok, err := s.Exists(ctx, "assets/abc"); ok || err != nil {
		t.Fatalf("exists before put: %v %v", ok, err)
	}
	if _, err := s.Get(ctx, "assets/abc"); !errors.Is(err, updates.ErrNotFound) {
		t.Fatalf("get before put: %v", err)
	}
	if err := s.Put(ctx, "assets/abc", []byte("bytes"), "image/png"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Exists(ctx, "assets/abc"); !ok || err != nil {
		t.Fatalf("exists after put: %v %v", ok, err)
	}
	obj, err := s.Get(ctx, "assets/abc")
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Body.Close()
	b, _ := io.ReadAll(obj.Body)
	if string(b) != "bytes" || obj.ContentType != "image/png" || obj.Size != 5 {
		t.Fatalf("got %q %q %d", b, obj.ContentType, obj.Size)
	}
}

func TestNewChecksConfig(t *testing.T) {
	for name, c := range map[string]Config{
		"no bucket":      {AccessKey: "a", SecretKey: "b"},
		"no keys":        {Bucket: "u"},
		"plain endpoint": {Bucket: "u", AccessKey: "a", SecretKey: "b", Endpoint: "r2.example.com"},
	} {
		if _, err := New(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
