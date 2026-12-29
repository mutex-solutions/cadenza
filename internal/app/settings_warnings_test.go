package app

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// saidAtStart is what a server with these settings logs about them.
func saidAtStart(t *testing.T, vars map[string]string, container bool) string {
	t.Helper()
	cfg, err := LoadConfig(env(vars))
	if err != nil {
		t.Fatal(err)
	}
	if container {
		cfg.InContainer()
	}
	var out bytes.Buffer
	(&Server{cfg: cfg, log: slog.New(slog.NewTextHandler(&out, nil))}).warnAboutSettings()
	return out.String()
}

func TestSaysThatPlainHTTPIsOpenBesideTheProxy(t *testing.T) {
	const said = "the public address is https, but this port"
	for _, tc := range []struct {
		url, addr string
		want      bool
	}{
		{"https://cadenza.example.com", ":8080", true},
		{"https://cadenza.example.com", "0.0.0.0:8080", true},
		{"HTTPS://cadenza.example.com", "[::]:8080", true},
		{"https://cadenza.example.com", "127.0.0.1:8080", false},
		{"https://cadenza.example.com", "localhost:8080", false},
		{"https://cadenza.example.com", "192.168.1.5:8080", false},
		{"http://192.168.1.5:8080", ":8080", false},
		{"", ":8080", false},
	} {
		vars := map[string]string{"CADENZA_PUBLIC_URL": tc.url, "CADENZA_ADDR": tc.addr}
		for container, level := range map[bool]string{false: "level=WARN", true: "level=INFO"} {
			out := saidAtStart(t, vars, container)
			if got := strings.Count(out, said); got != map[bool]int{true: 1}[tc.want] {
				t.Errorf("%s on %s, container %v: said it %d times, want it said %v\n%s", tc.url, tc.addr, container, got, tc.want, out)
			}
			if tc.want && !strings.Contains(out, level) {
				t.Errorf("container %v: want %s\n%s", container, level, out)
			}
			// deploy/compose/up.sh reads these words as "no HTTPS at all".
			if tc.want && strings.Contains(out, "reach this server unencrypted") {
				t.Errorf("up.sh would take this for a server without HTTPS:\n%s", out)
			}
		}
	}
}

// The port of a server without CADENZA_ADDR is on every address, too.
func TestSaysItForAPortTheServerPicked(t *testing.T) {
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_PUBLIC_URL": "https://cadenza.example.com"}))
	if err != nil {
		t.Fatal(err)
	}
	cfg.setPort(24680)
	if !cfg.httpBesideProxy() {
		t.Error("a picked port is open on every address")
	}
}

func TestWarnsAboutAWebAppWithoutHTTPS(t *testing.T) {
	const said = "people sign in on a web app without HTTPS"
	for _, tc := range []struct {
		url, web string
		want     bool
	}{
		{"https://api.example.com", "http://app.example.com", true},
		{"http://api.example.com", "http://app.example.com", true},
		{"https://api.example.com", "https://app.example.com", false},
		{"http://cadenza.example.com", "", false}, // one address, which has its own warning
		{"http://192.168.1.5:8080", "http://192.168.1.5:8081", false},
	} {
		out := saidAtStart(t, map[string]string{"CADENZA_PUBLIC_URL": tc.url, "CADENZA_WEB_URL": tc.web}, false)
		if got := strings.Contains(out, said); got != tc.want {
			t.Errorf("%s with the web app on %q: warned = %v, want %v\n%s", tc.url, tc.web, got, tc.want, out)
		}
	}
}

// Local mode beside a public web address starts as it always did, and says
// so; the address does not move a server into another mode either.
func TestLocalModeWarnsAboutAPublicWebApp(t *testing.T) {
	const said = "the server is in Local mode and answers only its own network"
	for _, tc := range []struct {
		mode, web string
		want      bool
	}{
		{"local", "https://app.example.com", true},
		{"", "https://app.example.com", true},
		{"public", "https://app.example.com", false},
		{"local", "http://192.168.1.5:8081", false},
		{"local", "", false},
	} {
		vars := map[string]string{"CADENZA_MODE": tc.mode, "CADENZA_PUBLIC_URL": "http://192.168.1.5:8080", "CADENZA_WEB_URL": tc.web}
		if out := saidAtStart(t, vars, false); strings.Contains(out, said) != tc.want {
			t.Errorf("mode %q, web app on %q: want the warning: %v\n%s", tc.mode, tc.web, tc.want, out)
		}
	}
}

// Switching to Local mode in Settings is refused beside a public web address,
// as it is beside a public URL.
func TestSettingsKnowThePublicWebApp(t *testing.T) {
	for web, want := range map[string]string{"https://app.example.com": "CADENZA_WEB_URL https://app.example.com", "": ""} {
		cfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_PUBLIC_URL": "http://192.168.1.5:8080", "CADENZA_WEB_URL": web}))
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.accountConfig().PublicAddress; got != want {
			t.Errorf("web app on %q: the public address is %q, want %q", web, got, want)
		}
	}
}
