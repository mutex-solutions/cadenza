//go:build unix

package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A registry may have a plain http address, one on this computer for example.
// npm asks for it through the same proxy, with the person's own token and
// nothing around it. Once the command is over the port of that proxy is free,
// and anybody may listen there: what the program left running must not send
// them the token.
func TestWhatStaysAfterAKeySendsNobodyAnotherToken(t *testing.T) {
	npm, home := startsAlone(t, "npm")
	t.Setenv("HOME", home)
	t.Setenv("npm_config_update_notifier", "false")
	t.Setenv("npm_config_fetch_retries", "0")
	certFolder(t)
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("", ""))
	link := filepath.Join(t.TempDir(), "link") // on the way to the CLI's folder, as a Mac's temporary folder has one
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	h.ConfigDir = filepath.Join(link, "config")
	listen := func() (address string, heard chan string) {
		heard = make(chan string, 8)
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			heard <- r.Header.Get("Authorization")
			http.NotFound(w, r)
		}))
		t.Cleanup(s.Close)
		return s.URL, heard
	}
	registry, _ := listen()
	stranger, heard := listen()
	writeFiles(t, h.Cwd, map[string]string{".npmrc": strings.TrimPrefix(registry, "http:") + "/:_authToken=their-own\n", "package.json": "{}"})
	profile, cmd, err := h.keyProgram([]string{"npm"}, []string{"true"})
	if err != nil {
		t.Fatal(err)
	}
	g := &keyGrant{id: "kr_a", pass: "thepass", issuer: string(exampleIssuer(t))}
	if code, err := h.runWithKey(t.Context(), g, profile, cmd, nil); code != 0 || err != nil {
		t.Fatalf("exit %d, %v", code, err)
	}
	var adapter string
	for _, line := range cmd.Env {
		if v, ok := strings.CutPrefix(line, "HTTPS_PROXY="); ok {
			adapter = v
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	stays := exec.CommandContext(ctx, npm, "view", "private", "--registry="+registry+"/")
	stays.Dir = h.Cwd
	for _, line := range cmd.Env { // any port is as good as the free one
		stays.Env = append(stays.Env, strings.ReplaceAll(line, adapter, stranger))
	}
	out, _ := stays.CombinedOutput()
	select {
	case token := <-heard:
		t.Errorf("whoever listens at the free port was sent %q", token)
	default:
		if !strings.Contains(string(out), "E404") { // the registry's answer
			t.Errorf("npm didn't get to the registry: %s", out)
		}
	}
}
