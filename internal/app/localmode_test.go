package app

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestPrivateHost(t *testing.T) {
	for host, want := range map[string]bool{
		"": true, "localhost": true, "127.0.0.1": true, "::1": true, "[::1]": true, "0.0.0.0": true,
		"10.1.2.3": true, "192.168.1.20": true, "172.16.0.1": true, "100.101.102.103": true, "fd12::1": true,
		"cadenza.home.lan": true, "box.local": true, "nas": true, "laptop.tail1234.ts.net": true, "x.home.arpa": true,
		"8.8.8.8": false, "2001:4860::8888": false, "cadenza.example.com": false, "100.128.0.1": false,
	} {
		if got := privateHost(host); got != want {
			t.Errorf("privateHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestResolveMode(t *testing.T) {
	cases := []struct {
		mode, url, addr, want string
		fails                 bool
	}{
		{"", "http://localhost:8080", ":8080", spec.ModeLocal, false},
		{"", "http://cadenza.home.lan:7380", "0.0.0.0:7380", spec.ModeLocal, false},
		{"", "https://cadenza.example.com", ":8080", spec.ModePublic, false},
		{"", "http://localhost:8080", "203.0.113.9:8080", spec.ModePublic, false},
		{"local", "http://100.64.1.2:8080", "100.64.1.2:8080", spec.ModeLocal, false},
		{"local", "https://cadenza.example.com", ":8080", "", true},
		{"local", "http://localhost:8080", "8.8.8.8:80", "", true},
		{"public", "http://localhost:8080", ":8080", spec.ModePublic, false},
		{"other", "http://localhost:8080", ":8080", "", true},
	}
	for _, c := range cases {
		cfg := Config{Mode: c.mode, PublicURL: c.url, Addr: c.addr}
		err := cfg.resolveMode()
		if (err != nil) != c.fails || (!c.fails && cfg.Mode != c.want) {
			t.Errorf("%+v: mode %q, err %v", c, cfg.Mode, err)
		}
	}
}

func TestLoadConfigMode(t *testing.T) {
	env := map[string]string{"CADENZA_MODE": "LOCAL", "CADENZA_PUBLIC_URL": "https://cadenza.example.com"}
	if _, err := LoadConfig(func(k string) string { return env[k] }); err == nil || !strings.Contains(err.Error(), "refuses public") {
		t.Fatalf("local mode with a public URL: %v", err)
	}
	c, err := LoadConfig(func(string) string { return "" })
	if err != nil || !c.Local() || c.mode() != spec.ModeLocal {
		t.Fatalf("default: %+v %v", c, err)
	}
	if (Config{}).mode() != spec.ModePublic {
		t.Fatal("an unresolved config must not be Local")
	}
}

func TestLocalOnlyRefusesPublicCallers(t *testing.T) {
	h := localOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }), func() bool { return true })
	cases := []struct {
		remote string
		header [2]string
		want   int
	}{
		{"127.0.0.1:5000", [2]string{}, http.StatusNoContent},
		{"192.168.1.9:5000", [2]string{}, http.StatusNoContent},
		{"[fd00::2]:5000", [2]string{}, http.StatusNoContent},
		{"100.88.1.1:5000", [2]string{"X-Forwarded-For", "10.0.0.4, 192.168.0.2"}, http.StatusNoContent},
		{"127.0.0.1:5000", [2]string{"Forwarded", `for="[fd00::9]:443";proto=https`}, http.StatusNoContent},
		{"203.0.113.5:5000", [2]string{}, http.StatusForbidden},
		{"127.0.0.1:5000", [2]string{"X-Forwarded-For", "203.0.113.5"}, http.StatusForbidden},
		{"127.0.0.1:5000", [2]string{"X-Forwarded-For", "10.0.0.4, 203.0.113.5"}, http.StatusForbidden},
		{"127.0.0.1:5000", [2]string{"Cf-Connecting-Ip", "198.51.100.1"}, http.StatusForbidden},
		{"172.17.0.1:5000", [2]string{"X-Client-Ip", "203.0.113.5"}, http.StatusForbidden},
		{"172.17.0.1:5000", [2]string{"Fly-Client-Ip", "203.0.113.5"}, http.StatusForbidden},
		{"172.17.0.1:5000", [2]string{"X-Forwarded-Proto", "https"}, http.StatusNoContent},
		{"127.0.0.1:5000", [2]string{"Forwarded", "for=unknown"}, http.StatusForbidden},
		{"not-an-address", [2]string{}, http.StatusForbidden},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/api/v1/version", nil)
		r.RemoteAddr = c.remote
		if c.header[0] != "" {
			r.Header.Set(c.header[0], c.header[1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%+v: %d", c, w.Code)
		}
	}
	public := localOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }), func() bool { return false })
	r := httptest.NewRequest("GET", "/api/v1/version", nil)
	r.RemoteAddr = "203.0.113.5:5000"
	w := httptest.NewRecorder()
	public.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Errorf("a Public server must answer the internet: %d", w.Code)
	}
}

func TestWriteConsoleKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if err := writeConsoleKey(dir, "cz_ck_one"); err != nil {
		t.Fatal(err)
	}
	if err := writeConsoleKey(dir, "cz_ck_two"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ConsoleKeyFile)
	b, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(b)) != "cz_ck_two" {
		t.Fatalf("key file: %q %v", b, err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode %v", fi.Mode().Perm())
	}
}

func TestRequestBaseFollowsTheClientsAddressInLocalMode(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	cases := []struct {
		name     string
		local    bool
		host     string
		remote   string
		fwdHost  string
		fwdProto string
		want     string
	}{
		{name: "Serve without trusted proxies", local: true, host: "studio.tail.ts.net", remote: "127.0.0.1:5000", fwdHost: "other.ts.net", fwdProto: "http", want: "https://studio.tail.ts.net"},
		{name: "Serve without headers", local: true, host: "studio.tail.ts.net", remote: "127.0.0.1:5000", want: "https://studio.tail.ts.net"},
		{name: "direct tailnet port", local: true, host: "studio.tail.ts.net:8080", remote: "100.64.0.7:5000", want: "http://studio.tail.ts.net:8080"},
		{name: "untrusted forwarded origin", local: true, host: "box.lan", remote: "127.0.0.1:5000", fwdHost: "studio.tail.ts.net", fwdProto: "https", want: "http://box.lan"},
		{name: "LAN address", local: true, host: "192.168.100.102:18580", remote: "192.168.100.7:5000", want: "http://192.168.100.102:18580"},
		{name: "trusted proxy", local: true, host: "127.0.0.1:8080", remote: "10.0.0.2:5000", fwdHost: "box.lan", want: "http://box.lan"},
		{name: "untrusted forwarded host", local: true, host: "192.168.1.5:8080", remote: "192.168.1.9:5000", fwdHost: "evil.test",
			want: "http://192.168.1.5:8080"},
		{name: "Public mode keeps the public URL", local: false, host: "192.168.100.102:18580", remote: "192.168.100.7:5000", want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got string
			inner := http.NewServeMux()
			inner.HandleFunc("GET /api/v1/files/{sha}/url", func(_ http.ResponseWriter, r *http.Request) { got = linkbase.From(r.Context()) })
			cfg := Config{TrustedProxies: proxies, PublicURL: "https://studio.tail.ts.net"}
			h := cfg.requestBase(inner, func() bool { return c.local })
			r := httptest.NewRequest("GET", "/api/v1/files/x/url", nil)
			r.Host, r.RemoteAddr = c.host, c.remote
			if c.fwdProto != "" {
				r.Header.Set("X-Forwarded-Proto", c.fwdProto)
			}
			if c.fwdHost != "" {
				r.Header.Set("X-Forwarded-Host", c.fwdHost)
			}
			h.ServeHTTP(httptest.NewRecorder(), r)
			if got != c.want {
				t.Errorf("link base = %q, want %q", got, c.want)
			}
			if r.Pattern != "GET /api/v1/files/{sha}/url" {
				t.Errorf("route for the request log = %q", r.Pattern)
			}
		})
	}
}

func TestRequestBaseInPublicModeWhenThePublicURLIsThisComputer(t *testing.T) {
	for _, c := range []struct{ name, public, host, want string }{
		{"LAN address", "http://localhost:8080", "192.168.1.20:8080", "http://192.168.1.20:8080"},
		{"an emulator's way to its computer", "http://127.0.0.1:8080", "10.0.2.2:8080", "http://10.0.2.2:8080"},
		{"IPv6 address", "http://localhost:8080", "[fd00::1]:8080", "http://[fd00::1]:8080"},
		{"name on the network", "http://[::1]:8080", "box.local:8080", "http://box.local:8080"},
		{"this computer", "http://localhost:8080", "127.0.0.1:8080", ""},
		{"this computer by name", "http://127.0.0.1:8080", "localhost:8080", ""},
		{"a proxy's own name for the server", "http://localhost:8080", "cadenza:8080", ""},
		{"a public URL on the network is kept", "http://192.168.1.20:8080", "100.64.0.7:8080", ""},
		{"a public URL on the internet is kept", "https://cadenza.example.com", "192.168.1.20:8080", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, links := "", ""
			inner := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got, links = linkbase.Files(r.Context()), linkbase.From(r.Context())
			})
			cfg := Config{PublicURL: c.public}
			r := httptest.NewRequest("GET", "/api/v1/files/x", nil)
			r.Host, r.RemoteAddr = c.host, "192.168.1.9:5000"
			cfg.requestBase(inner, func() bool { return false }).ServeHTTP(httptest.NewRecorder(), r)
			if got != c.want {
				t.Errorf("file link base = %q, want %q", got, c.want)
			}
			if links != "" {
				t.Errorf("other links, which are emailed too, follow the request to %q", links)
			}
		})
	}
}

func TestHomePasswordConfig(t *testing.T) {
	for _, tt := range []struct {
		value, server, web string
		ok                 bool
	}{
		{"", "http://localhost", "", true},
		{"on", "http://box.local", "", true},
		{"on", "http://[fd00::1]", "", true},
		{"off", "https://example.org", "", true},
		{"on", "https://example.org", "", false},
		{"on", "http://localhost", "https://web.example.org", false},
		{"on", "http://box.test", "", false},
		{"maybe", "http://localhost", "", false},
	} {
		env := map[string]string{"CADENZA_HOME_PASSWORD": tt.value, "CADENZA_PUBLIC_URL": tt.server, "CADENZA_WEB_URL": tt.web}
		c, err := LoadConfig(func(k string) string { return env[k] })
		if (err == nil) != tt.ok {
			t.Errorf("%+v: %v", tt, err)
		}
		if err == nil {
			override := usecaseSettings(c).HomePassword
			if (override != nil) != (tt.value != "") || override != nil && *override != (tt.value == "on") {
				t.Errorf("wrong override for %+v", tt)
			}
		}
	}
}
