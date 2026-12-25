package updatecheck

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// testKey stands for the key of a release.
func testKey() []byte { return bytes.Repeat([]byte{0xc1}, sha256.Size) }

func testClient(url string) *Client {
	return &Client{version: "0.4.0", method: "compose", endpoint: url, key: testKey}
}

func headerMap(hs [][2]string) map[string]string {
	out := map[string]string{}
	for _, h := range hs {
		out[h[0]] = h[1]
	}
	return out
}

// The worked examples of the request, which the update service must accept.
func TestRequestVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/request.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Master  string
		Vectors []struct {
			Version, Method, Mode, Key, Message, Request string
			Headers                                      map[string]string
		}
	}
	if err := json.Unmarshal(raw, &file); err != nil || len(file.Vectors) == 0 {
		t.Fatalf("%d vectors, %v", len(file.Vectors), err)
	}
	for _, v := range file.Vectors {
		m := hmac.New(sha256.New, []byte(file.Master))
		m.Write([]byte(v.Version))
		key := m.Sum(nil)
		if hex.EncodeToString(key) != v.Key {
			t.Errorf("%s: key %x", v.Version, key)
		}
		part := strings.Split(v.Message, ":") // the id, the time, the random number
		at, err := strconv.ParseInt(part[1], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		c := &Client{key: func() []byte { return key }, version: v.Version, method: v.Method, endpoint: endpoint}
		if got := "GET " + c.url(v.Mode); got != v.Request {
			t.Errorf("%s: %s", v.Version, got)
		}
		if got := headerMap(c.headers(part[0], time.Unix(at, 0), part[2])); !maps.Equal(got, v.Headers) {
			t.Errorf("%s: headers %v, want %v", v.Version, got, v.Headers)
		}
	}
}

// The whole request as it arrives holds what docs/update-check.md lists and
// nothing else, over HTTP/1.1 and over HTTP/2.
func TestTheRequestIsWhatTheDocsList(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/update-check.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, _ := strings.Cut(string(doc), "\n## What is sent\n")
	table, always, _ := strings.Cut(table, "\n\nHTTP itself adds ")
	always, _, found := strings.Cut(always, "\n\n**Never in the request:**")
	if !found {
		t.Fatal("docs/update-check.md has no table of what is sent, with what HTTP adds after it")
	}
	section := table + always
	for _, http2 := range []bool{false, true} {
		var got *http.Request
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r
			w.WriteHeader(http.StatusNoContent)
		}))
		srv.EnableHTTP2 = http2
		srv.StartTLS()
		defer srv.Close()
		trust(t, srv)
		if result, latest := testClient(srv.URL).Ask(context.Background(), "the-id", "local"); result != "ok" || latest != "" {
			t.Fatalf("%q %q", result, latest)
		}
		if got.ProtoAtLeast(2, 0) != http2 {
			t.Fatalf("asked over %s", got.Proto)
		}
		if got.Method != http.MethodGet || got.ContentLength != 0 || len(got.TransferEncoding) != 0 {
			t.Errorf("%s: %s with a body of %d", got.Proto, got.Method, got.ContentLength)
		}
		sent := slices.Concat(slices.Collect(maps.Keys(got.URL.Query())), slices.Collect(maps.Keys(got.Header)))
		slices.Sort(sent)
		want := []string{"Accept", "Connection", "User-Agent", "X-Client-Session", "X-Client-Version", "X-Request-Id", "X-Request-Time",
			"X-Request-Token", "method", "mode"}
		if http2 {
			want = slices.Delete(want, 1, 2) // HTTP/2 has no Connection
		}
		if !slices.Equal(sent, want) {
			t.Errorf("%s: sent %q, want %q", got.Proto, sent, want)
		}
		for _, name := range want {
			if !strings.Contains(section, "`"+name) {
				t.Errorf("docs/update-check.md does not list %s", name)
			}
		}
	}
}

// trust makes the client accept the certificate of srv, for this test.
func trust(t *testing.T, srv *httptest.Server) {
	old := httpClient.Transport
	t.Cleanup(func() { httpClient.Transport = old })
	tr := old.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs}
	httpClient.Transport = tr
}

func TestAnswers(t *testing.T) {
	const good = `{"version":"0.4.1","url":"https://github.com/mutex-solutions/cadenza/releases/tag/v0.4.1","notes":"ignored"}`
	pad := func(n int) string { return good + strings.Repeat(" ", n-len(good)) }
	for name, a := range map[string]struct {
		status               int
		body, result, latest string
	}{
		"a release":                  {200, good, "ok", "0.4.1"},
		"4096 bytes":                 {200, pad(4096), "ok", "0.4.1"},
		"4097 bytes":                 {200, pad(4097), "bad_answer", ""},
		"no JSON":                    {200, "<html>", "bad_answer", ""},
		"empty":                      {200, "", "bad_answer", ""},
		"a release candidate":        {200, strings.ReplaceAll(good, "0.4.1", "0.4.1-rc.1"), "bad_answer", ""},
		"markup as a version":        {200, strings.ReplaceAll(good, "0.4.1", "0.4.1<b>"), "bad_answer", ""},
		"a line after the version":   {200, strings.ReplaceAll(good, "0.4.1", `0.4.1\n`), "bad_answer", ""},
		"a leading zero":             {200, strings.ReplaceAll(good, "0.4.1", "0.04.1"), "bad_answer", ""},
		"another host":               {200, strings.Replace(good, "github.com", "github.example", 1), "bad_answer", ""},
		"the URL of another version": {200, strings.Replace(good, `"0.4.1"`, `"0.5.0"`, 1), "bad_answer", ""},
		"not known yet":              {204, "", "ok", ""},
		"refused":                    {401, "", "http_401", ""},
		"an error with a good body":  {500, good, "http_500", ""},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(a.status)
				_, _ = w.Write([]byte(a.body))
			}))
			defer srv.Close()
			if result, latest := testClient(srv.URL).Ask(context.Background(), "id", "local"); result != a.result || latest != a.latest {
				t.Errorf("%q %q, want %q %q", result, latest, a.result, a.latest)
			}
		})
	}
	if result, _ := testClient("http://127.0.0.1:1").Ask(context.Background(), "id", "local"); result != "unreachable" {
		t.Errorf("nobody listens: %q", result)
	}
}

// A redirect would take the id to another host.
func TestNoRedirectAndTheProxyOfTheProcess(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the redirect was followed") }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer srv.Close()
	if result, _ := testClient(srv.URL).Ask(context.Background(), "id", "local"); result != "http_302" {
		t.Errorf("result %q", result)
	}
	if tr := httpClient.Transport.(*http.Transport); tr.Proxy == nil {
		t.Error("the client ignores HTTPS_PROXY")
	}
	if httpClient.Jar != nil || httpClient.Timeout != 10*time.Second {
		t.Errorf("jar %v, timeout %s", httpClient.Jar, httpClient.Timeout)
	}
}

// This build has no key, like every build but a release's.
func TestABuildWithoutAKey(t *testing.T) {
	if New("0.4.0", "binary") != nil {
		t.Error("a build without a key has a client")
	}
	var out bytes.Buffer
	Describe(&out, "dev")
	for _, want := range []string{"version: dev\n", "signing key: absent\n", "\nX-Request-Token: none: ", "\nX-Client-Session: 00000000-0000-"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q lacks %q", out.String(), want)
		}
	}
	if a, b := nonce(), nonce(); a == b || len(a) != 64 {
		t.Errorf("nonces %s %s", a, b)
	}
}
