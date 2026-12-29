package app

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestWarnsWhenTheWebAppIsOnAnUnrelatedDomain(t *testing.T) {
	const warning = "nobody can sign in to the web app: it is on another domain"
	for web, warns := range map[string]bool{
		"":                            false, // one address
		"https://app.cadenza.test":    false,
		"https://cadenza.example.com": true,
	} {
		cfg, err := LoadConfig(env(map[string]string{"CADENZA_PUBLIC_URL": apiURL, "CADENZA_WEB_URL": web}))
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		(&Server{cfg: cfg, log: slog.New(slog.NewTextHandler(&out, nil))}).warnAboutSettings()
		if got := strings.Contains(out.String(), warning); got != warns {
			t.Errorf("web address %q: warned = %v, want %v\n%s", web, got, warns, out.String())
		}
		if warns && (!strings.Contains(out.String(), web) || !strings.Contains(out.String(), apiURL)) {
			t.Errorf("the warning names neither address:\n%s", out.String())
		}
	}
}

// Signing in was tried at each pair of names with WebKit on a Mac: safari says
// whether the browser stayed signed in after a reload.
func TestWarnsWhenSafariKeepsNoSignInForTheTwoNames(t *testing.T) {
	const nobody, safariOnly = "nobody can sign in to the web app: ", "nobody can sign in to the web app with Safari or on an iPhone: "
	for _, tc := range []struct {
		web, api string
		want     string
	}{
		{"app.example.com", "api.example.com", ""},
		{"app.fritz.box", "api.fritz.box", ""},
		{"app.me.duckdns.org", "api.me.duckdns.org", ""},
		{"app.my.home.arpa", "api.my.home.arpa", ""},
		{"home.lan:8443", "home.lan:9443", ""},
		{"nas:8443", "nas:9443", ""},
		{"192.168.1.5:8443", "192.168.1.5:9443", ""},
		{"app.home.lan", "api.home.lan", safariOnly},
		{"home.lan", "api.home.lan", safariOnly},
		{"app.cadenza.home.lan", "api.cadenza.home.lan", safariOnly},
		{"app.home.local", "api.home.local", safariOnly},
		{"app.home.internal", "api.home.internal", safariOnly},
		{"app.cadenza.localhost", "api.cadenza.localhost", safariOnly},
		{"app.home.arpa", "api.home.arpa", nobody},
		{"app.nas", "api.nas", nobody},
		{"app.localhost", "api.localhost", nobody},
		{"me-app.duckdns.org", "me-api.duckdns.org", nobody},
	} {
		cfg := Config{PublicURL: "https://" + tc.api, Hosted: Hosted{WebURL: "https://" + tc.web}}
		var out bytes.Buffer
		(&Server{cfg: cfg, log: slog.New(slog.NewTextHandler(&out, nil))}).warnAboutSettings()
		got := ""
		for _, w := range []string{nobody, safariOnly} {
			if strings.Contains(out.String(), w) {
				got += w
			}
		}
		if got != tc.want {
			t.Errorf("%s and %s: warned %q, want %q", tc.web, tc.api, got, tc.want)
		}
		if tc.want == safariOnly && (!strings.Contains(out.String(), "one name") || !strings.Contains(out.String(), "CADENZA_WEB_URL unset")) {
			t.Errorf("%s and %s: the warning names no way out:\n%s", tc.web, tc.api, out.String())
		}
	}
}
