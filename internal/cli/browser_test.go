package cli

import (
	"net/url"
	"strings"
	"testing"
)

func TestApproveLink(t *testing.T) {
	got := approveLink("http://localhost:7380", "9A9-QFP", "my laptop")
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if u.Path != "/machines" || u.Query().Get("pair") != "9A9-QFP" || u.Query().Get("name") != "my laptop" {
		t.Fatalf("link %s", got)
	}
	if strings.Contains(approveLink("https://c.example.com", "AAA-BBB", ""), "name=") {
		t.Fatal("an empty name must be left out")
	}
}

func TestDesktopOpener(t *testing.T) {
	env := func(kv ...string) func(string) string {
		m := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		name string
		goos string
		env  func(string) string
		want bool
	}{
		{"mac", "darwin", env(), true},
		{"windows", "windows", env(), true},
		{"linux desktop", "linux", env("DISPLAY", ":0"), true},
		{"linux wayland", "linux", env("WAYLAND_DISPLAY", "wayland-0"), true},
		{"linux without a display", "linux", env(), false},
		{"over ssh", "darwin", env("SSH_CONNECTION", "1.2.3.4 22 5.6.7.8 22"), false},
		{"in CI", "linux", env("CI", "true", "DISPLAY", ":0"), false},
		{"unknown OS", "plan9", env(), false},
	}
	for _, c := range cases {
		if got := desktopOpener(c.goos, c.env) != nil; got != c.want {
			t.Errorf("%s: opener %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLoginShowsAndOpensTheApproveLink(t *testing.T) {
	w := newWorld(t)
	var opened []string
	app := w.app(&strings.Builder{})
	app.OpenURL = func(u string) error { opened = append(opened, u); return nil }
	if code := app.Run([]string{"login", w.srv.URL}); code != 0 {
		t.Fatalf("login exit %d: %s", code, w.stderr.String())
	}
	if len(opened) != 1 || !strings.HasPrefix(opened[0], w.srv.URL+"/machines?") || !strings.Contains(opened[0], "name=vm-03") {
		t.Fatalf("opened %v", opened)
	}
	if !strings.Contains(w.stderr.String(), opened[0]) {
		t.Fatal("the link must also be printed, for when no browser opens")
	}

	opened = nil
	w = newWorld(t)
	app = w.app(&strings.Builder{})
	app.OpenURL = func(u string) error { opened = append(opened, u); return nil }
	if code := app.Run([]string{"login", "--no-browser", w.srv.URL}); code != 0 {
		t.Fatalf("login --no-browser exit %d", code)
	}
	if len(opened) != 0 {
		t.Fatal("--no-browser must not open a browser")
	}
}
