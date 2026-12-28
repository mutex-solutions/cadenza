//go:build unix

package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/leaf"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// The real programs read a private package through the adapter, with the
// grant's real certificate and nothing but the environment a program gets,
// even where the project tells npm to go around a proxy.
func TestRealProgramsReadThroughAdapter(t *testing.T) {
	for _, c := range []struct{ program, args, want string }{
		{"curl", "-sS -H @pass https://" + privateHost + "/private", privatePackage},
		{"npm", "view private dist-tags.latest --registry=https://" + privateHost + "/", "1.2.3"},
	} {
		t.Run(c.program, func(t *testing.T) {
			path, err := exec.LookPath(c.program)
			if err != nil {
				t.Skip("not on this computer")
			}
			now := time.Now()
			cert, issuer, err := leaf.Issue(privateHost, now.Add(-time.Minute), now.Add(10*time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			openerAt(t, keywire.Reply{OK: true}, proxyFor(cert))
			addr, stop, err := (&App{}).keyAdapter(t.Context(), "kr_b")
			if err != nil {
				t.Fatal(err)
			}
			defer stop()
			file, remove, err := certApp(t).keyCertFile(issuer)
			if err != nil {
				t.Fatal(err)
			}
			defer remove()
			project := t.TempDir()
			for name, text := range map[string]string{".npmrc": "noproxy=" + privateHost + "\n", "package.json": "{}", "pass": "Authorization: Bearer thepass\n"} {
				if err := os.WriteFile(filepath.Join(project, name), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, path, strings.Fields(c.args)...)
			cmd.Dir = project
			cmd.Env = []string{
				"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(),
				"npm_config_update_notifier=false", "npm_config_fetch_retries=0", // for the test alone: quiet, and quick to fail
				"HTTPS_PROXY=" + addr, "https_proxy=" + addr, "npm_config_https_proxy=" + addr, "npm_config_noproxy=none.invalid",
				"SSL_CERT_FILE=" + file, "CURL_CA_BUNDLE=" + file, "NODE_EXTRA_CA_CERTS=" + file, "npm_config_cafile=" + file,
				"npm_config_//" + privateHost + "/:_authToken=thepass", "npm_config_ignore_scripts=true", "npm_config_maxsockets=4",
			}
			try := exec.CommandContext(ctx, path, "--version")
			try.Dir, try.Env = cmd.Dir, cmd.Env[:2] // none of the settings: a fault in those must show below
			if out, err := try.CombinedOutput(); err != nil {
				t.Skipf("doesn't start with a home of its own, as a version manager's stand-in: %v: %s", err, out)
			}
			out, err := cmd.CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != c.want {
				t.Errorf("%v: %s", err, out)
			}
		})
	}
}
