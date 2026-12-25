package app

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestSameSite(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"cadenza.example.com", "cadenza.example.com", true},
		{"cadenza.example.com", "cadenza-api.example.com", true},
		{"example.com", "api.example.com", true},
		{"App.Example.com.", "api.example.com", true},
		{"app.cadenza.localhost", "api.cadenza.localhost", true},
		{"app.tail1.ts.net", "api.tail1.ts.net", true},
		{"192.168.1.5", "192.168.1.5", true},
		{"nas", "nas", true},
		{"cadenza.example.com", "cadenza.example.org", false},
		{"one.co.uk", "two.co.uk", false},
		{"one.github.io", "two.github.io", false},
		{"cadenza.pages.dev", "api.example.com", false},
		{"10.0.1.5", "192.0.1.5", false},
		{"localhost", "127.0.0.1", false},
		{"nas", "mini", false},
	}
	for _, tc := range cases {
		if got := sameSite(tc.a, tc.b); got != tc.want {
			t.Errorf("sameSite(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
		if got := sameSite(tc.b, tc.a); got != tc.want {
			t.Errorf("sameSite(%q, %q) = %v, want %v", tc.b, tc.a, got, tc.want)
		}
	}
}

func TestWarnsWhenTheWebAppIsOnAnUnrelatedDomain(t *testing.T) {
	const warning = "nobody can sign in to the web app"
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
