package updates

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type reply struct {
	status  int
	header  http.Header
	raw     []byte
	part    string // the one part's name
	body    string // its body
	partSig string // its expo-signature
}

func get(t *testing.T, s *Server, path string, header map[string]string) reply {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	r := reply{status: rec.Code, header: rec.Header(), raw: rec.Body.Bytes()}
	if cc := r.header.Get("Cache-Control"); r.status >= 400 && cc != "no-store" {
		t.Errorf("%s: %d with Cache-Control %q; no cache may keep an error", path, r.status, cc)
	}
	mt, params, err := mime.ParseMediaType(rec.Header().Get("Content-Type"))
	if err != nil || mt != "multipart/mixed" {
		return r
	}
	mr := multipart.NewReader(bytes.NewReader(r.raw), params["boundary"])
	p, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(p)
	r.part, r.body, r.partSig = p.FormName(), string(b), p.Header.Get("expo-signature")
	if _, err := mr.NextPart(); err != io.EOF {
		t.Fatalf("more than one part: %v", err)
	}
	return r
}

func appHeaders(platform, current, embedded string) map[string]string {
	h := map[string]string{
		"expo-protocol-version":   "1",
		"expo-platform":           platform,
		"expo-runtime-version":    "1.0.0",
		"accept":                  "multipart/mixed,application/expo+json,application/json",
		"expo-expect-signature":   `sig, keyid="main", alg="rsa-v1_5-sha256"`,
		"Expo-Embedded-Update-ID": embedded,
	}
	if current != "" {
		h["Expo-Current-Update-ID"] = current
	}
	return h
}

func publishedServer(t *testing.T) (*Server, *memStore, []Published) {
	t.Helper()
	store := newMemStore()
	out, err := newTestPublisher(t, store, time.Now()).Publish(context.Background(),
		PublishInput{Dist: writeExport(t), Runtime: "1.0.0", Platforms: []string{"ios", "android"}})
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, slog.New(slog.DiscardHandler)), store, out
}

func checkProtocolHeaders(t *testing.T, r reply) {
	t.Helper()
	if r.header.Get("expo-protocol-version") != "1" || r.header.Get("expo-sfv-version") != "0" ||
		r.header.Get("Cache-Control") != "private, max-age=0" {
		t.Fatalf("protocol headers %v", r.header)
	}
}

func TestManifestServesTheSignedUpdate(t *testing.T) {
	s, store, out := publishedServer(t)
	const embedded = "11111111-1111-4111-8111-111111111111"
	r := get(t, s, "/manifest", appHeaders("ios", embedded, embedded))
	if r.status != http.StatusOK || r.part != "manifest" {
		t.Fatalf("status %d part %q: %s", r.status, r.part, r.raw)
	}
	checkProtocolHeaders(t, r)
	doc, _ := readManifestDoc(t, store, "1.0.0", "ios", out[0].UpdateID)
	if r.body != doc.Body || r.partSig != doc.Signature {
		t.Fatal("the manifest part is not the stored bytes and signature")
	}
	newTestKey(t).verify(t, r.partSig, []byte(r.body))
	// The iOS client reads the part header names case-sensitively.
	if !bytes.Contains(r.raw, []byte("\r\nexpo-signature: sig=")) || !bytes.Contains(r.raw, []byte(`content-disposition: form-data; name="manifest"`)) {
		t.Fatalf("part headers are not lower case:\n%s", r.raw)
	}
}

func TestManifestSaysNoUpdateToAPhoneThatHasIt(t *testing.T) {
	s, _, out := publishedServer(t)
	r := get(t, s, "/manifest", appHeaders("android", out[1].UpdateID, "11111111-1111-4111-8111-111111111111"))
	if r.status != http.StatusOK || r.part != "directive" || r.body != `{"type":"noUpdateAvailable"}` {
		t.Fatalf("status %d part %q body %s", r.status, r.part, r.body)
	}
	checkProtocolHeaders(t, r)
	newTestKey(t).verify(t, r.partSig, []byte(r.body))
}

func TestManifestRollsBackToEmbedded(t *testing.T) {
	s, store, _ := publishedServer(t)
	if _, err := newTestPublisher(t, store, time.Now()).Rollback(context.Background(), RollbackInput{Runtime: "1.0.0", Platforms: []string{"ios"}}); err != nil {
		t.Fatal(err)
	}
	const embedded = "11111111-1111-4111-8111-111111111111"
	r := get(t, s, "/manifest", appHeaders("ios", "22222222-2222-4222-8222-222222222222", embedded))
	if r.part != "directive" || !strings.Contains(r.body, `"type":"rollBackToEmbedded"`) {
		t.Fatalf("part %q body %s", r.part, r.body)
	}
	newTestKey(t).verify(t, r.partSig, []byte(r.body))
	// A phone already on the embedded bundle is told there is nothing new.
	if r := get(t, s, "/manifest", appHeaders("ios", embedded, embedded)); r.body != `{"type":"noUpdateAvailable"}` {
		t.Fatalf("on embedded: %s", r.body)
	}
	// Protocol 0 has no directives: an empty answer.
	h := appHeaders("ios", "", embedded)
	h["expo-protocol-version"] = "0"
	if r := get(t, s, "/manifest", h); r.status != http.StatusNoContent {
		t.Fatalf("protocol 0 rollback: %d", r.status)
	}
}

func TestManifestWithNothingPublished(t *testing.T) {
	s := NewServer(newMemStore(), slog.New(slog.DiscardHandler))
	r := get(t, s, "/manifest", appHeaders("ios", "", ""))
	if r.status != http.StatusNoContent || len(r.raw) != 0 {
		t.Fatalf("status %d body %q", r.status, r.raw)
	}
	checkProtocolHeaders(t, r)
}

func TestManifestRejectsBadRequests(t *testing.T) {
	s, _, _ := publishedServer(t)
	for name, tc := range map[string]struct {
		key, value string
		status     int
	}{
		"unknown platform":  {"expo-platform", "web", http.StatusBadRequest},
		"runtime traversal": {"expo-runtime-version", "../../pointers", http.StatusBadRequest},
		"no runtime":        {"expo-runtime-version", "", http.StatusBadRequest},
		"protocol 2":        {"expo-protocol-version", "2", http.StatusNotAcceptable},
		"json only":         {"accept", "application/json", http.StatusNotAcceptable},
	} {
		h := appHeaders("ios", "", "")
		h[tc.key] = tc.value
		if r := get(t, s, "/manifest", h); r.status != tc.status {
			t.Errorf("%s: status %d, want %d", name, r.status, tc.status)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/manifest", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("POST: %d %v", rec.Code, rec.Header())
	}
}

func TestAssetsStreamWithLongCache(t *testing.T) {
	s, _, _ := publishedServer(t)
	key, _ := sha(iconPNG)
	r := get(t, s, "/assets/"+key, nil)
	if r.status != http.StatusOK || string(r.raw) != string(iconPNG) {
		t.Fatalf("status %d body %q", r.status, r.raw)
	}
	if r.header.Get("Content-Type") != "image/png" || r.header.Get("Cache-Control") != "public, max-age=31536000, immutable" ||
		r.header.Get("Content-Length") != "9" {
		t.Fatalf("headers %v", r.header)
	}
	missing, _ := sha([]byte("missing"))
	for _, path := range []string{"/assets/" + missing, "/assets/not-a-hash", "/assets/..%2Fpointers%2F1.0.0%2Fios.json", "/nothing"} {
		if r := get(t, s, path, nil); r.status != http.StatusNotFound {
			t.Errorf("%s: %d", path, r.status)
		}
	}
}

func TestHealthz(t *testing.T) {
	r := get(t, NewServer(newMemStore(), slog.New(slog.DiscardHandler)), "/healthz", nil)
	if r.status != http.StatusOK || string(r.raw) != "ok\n" {
		t.Fatalf("%d %q", r.status, r.raw)
	}
}

// A signed manifest names its platform; one found under the other
// platform's key (a bucket mix-up or tampering) is not served.
func TestManifestForTheOtherPlatformIsRefused(t *testing.T) {
	s, store, out := publishedServer(t)
	ctx := context.Background()
	android, _ := readManifestDoc(t, store, "1.0.0", "android", out[1].UpdateID)
	if err := writeJSON(ctx, store, updateKey("1.0.0", "ios", out[0].UpdateID), android); err != nil {
		t.Fatal(err)
	}
	const embedded = "11111111-1111-4111-8111-111111111111"
	if r := get(t, s, "/manifest", appHeaders("ios", embedded, embedded)); r.status != http.StatusBadGateway || r.part != "" {
		t.Fatalf("status %d part %q", r.status, r.part)
	}
	if r := get(t, s, "/manifest", appHeaders("android", embedded, embedded)); r.status != http.StatusOK || r.part != "manifest" {
		t.Fatalf("android: status %d part %q", r.status, r.part)
	}
}
