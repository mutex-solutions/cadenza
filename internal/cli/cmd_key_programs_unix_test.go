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

// startsAlone skips the test unless the program is here and starts with a home
// of its own.
func startsAlone(t *testing.T, name string) (path, home string) {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skip("not on this computer")
	}
	home = t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	try := exec.CommandContext(ctx, path, "--version")
	try.Dir, try.Env = home, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home}
	if out, err := try.CombinedOutput(); err != nil {
		t.Skipf("doesn't start with a home of its own: %v: %s", err, out)
	}
	return path, home
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		name = filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Real programs read a private package with the environment they get, whatever
// the shell and the project say about going around a proxy. The service has a
// name no network has, so nothing here leaves the computer.
func TestRealProgramsUseAKey(t *testing.T) {
	for _, c := range []struct{ program, script, want string }{
		{"curl", `printf 'Authorization: Bearer %s\n' "$NPM_TOKEN" | curl -sS -H @- https://` + privateHost + `/private`, privatePackage},
		{"npm", "npm view private dist-tags.latest --registry=https://" + privateHost + "/", "1.2.3"},
	} {
		t.Run(c.program, func(t *testing.T) {
			_, home := startsAlone(t, c.program)
			for name, value := range map[string]string{"HOME": home, "NO_PROXY": "*", "no_proxy": privateHost, "NPM_CONFIG_NOPROXY": privateHost,
				"npm_config_update_notifier": "false", "npm_config_fetch_retries": "0"} { // the last two: quiet, and quick to fail
				t.Setenv(name, value)
			}
			now := time.Now()
			cert, issuer, err := leaf.Issue(privateHost, now.Add(-time.Minute), now.Add(10*time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			openerAt(t, keywire.Reply{OK: true}, proxyFor(cert))
			h := newKeyHome(t, stateServer("", ""))
			writeFiles(t, h.Cwd, map[string]string{".npmrc": "noproxy=" + privateHost + "\n", "package.json": "{}"})
			profile := keywire.Profiles()[0]
			for i, name := range profile.PassEnv {
				profile.PassEnv[i] = strings.Replace(name, "registry.npmjs.org", privateHost, 1)
			}
			_, cmd, err := h.keyProgram([]string{"npm"}, []string{"sh", "-c", c.script})
			if err != nil {
				t.Fatal(err)
			}
			code, err := h.runWithKey(t.Context(), &keyGrant{id: "kr_a", pass: "thepass", issuer: string(issuer)}, profile, cmd, nil)
			if err != nil || code != 0 || strings.TrimSpace(h.out.String()) != c.want {
				t.Errorf("exit %d, %v: %s%s", code, err, &h.out, &h.errOut)
			}
		})
	}
}

// Some shells drop a variable whose name is no word, as npm's name
// for the pass is. npm finds the pass all the same: env takes the name away
// here, so that this shows with every shell. It comes before the tokens in the
// .npmrc of the project, the person and the system, whose other lines go on
// working, and so does what the person tells Node.
func TestNpmFindsThePassWhereItsNameIsDropped(t *testing.T) {
	npm, home := startsAlone(t, "npm")
	now := time.Now()
	cert, issuer, err := leaf.Issue(privateHost, now.Add(-time.Minute), now.Add(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	openerAt(t, keywire.Reply{OK: true}, proxyFor(cert))
	h := newKeyHome(t, stateServer("", ""))
	own := "//" + privateHost + "/:_authToken=their-own\n"
	writeFiles(t, h.Cwd, map[string]string{".npmrc": own + "init-version=7.7.7\n", "package.json": "{}"})
	writeFiles(t, home, map[string]string{".npmrc": own + "init-author-name=person\n", "system": own + "init-license=SYSTEM\n",
		"theirs.cjs": "process.env.THEIRS = 'runs';\n"})
	h.ConfigDir = filepath.Join(home, `a "b\ c`) // a path Node reads only in quotes
	for name, value := range map[string]string{"HOME": home, "npm_config_globalconfig": filepath.Join(home, "system"),
		"NODE_OPTIONS":               "--require=" + filepath.Join(home, "theirs.cjs"),
		"npm_config_update_notifier": "false", "npm_config_fetch_retries": "0"} { // the last two: quiet, and quick to fail
		t.Setenv(name, value)
	}
	profile := keywire.Profiles()[0]
	drop := []string{"env"}
	for i, name := range profile.PassEnv {
		profile.PassEnv[i] = strings.Replace(name, "registry.npmjs.org", privateHost, 1)
		if strings.Contains(name, "/") {
			drop = append(drop, "-u", profile.PassEnv[i])
		}
	}
	// The last line is a program whose environment has no pass at all.
	script := `"$0" view private dist-tags.latest --registry=https://` + privateHost + `/ && "$0" config get init-version init-author-name init-license && node -p process.env.THEIRS &&
		env -u NPM_TOKEN node -p 'Object.keys(process.env).filter((name) => name.includes("//")).length'`
	_, cmd, err := h.keyProgram([]string{"npm"}, append(drop, "sh", "-c", script, npm))
	if err != nil {
		t.Fatal(err)
	}
	code, err := h.runWithKey(t.Context(), &keyGrant{id: "kr_a", pass: "thepass", issuer: string(issuer)}, profile, cmd, nil)
	if want := "1.2.3\ninit-version=7.7.7\ninit-author-name=person\ninit-license=SYSTEM\nruns\n0\n"; err != nil || code != 0 || h.out.String() != want {
		t.Errorf("exit %d, %v: %s%s", code, err, &h.out, &h.errOut)
	}
}

// An installed package's script would have the pass in its environment, so
// none runs, also when the project or the shell asks for scripts.
func TestInstalledPackagesRunNoScriptWithAKey(t *testing.T) {
	npm, home := startsAlone(t, "npm")
	t.Setenv("HOME", home)
	t.Setenv("NPM_CONFIG_IGNORE_SCRIPTS", "false")
	certFolder(t)
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("waiting", "no"))
	seen := filepath.Join(home, "seen")
	writeFiles(t, h.Cwd, map[string]string{".npmrc": "ignore-scripts=false\n", "package.json": `{"dependencies":{"dep":"file:dep"}}`,
		"dep/package.json": `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"echo \"$NPM_TOKEN\" > '` + seen + `'"}}`})
	install := []string{"install", "--offline", "--install-links", "--no-audit", "--no-fund"}
	if code := h.key(t, append([]string{"use", "npm", "--", npm}, install...)...); code != 0 {
		t.Fatalf("exit %d: %s%s", code, &h.out, &h.errOut)
	}
	if _, err := os.Stat(filepath.Join(h.Cwd, "node_modules", "dep", "package.json")); err != nil {
		t.Fatalf("nothing was installed: %v", err)
	}
	if got, err := os.ReadFile(seen); err == nil {
		t.Errorf("a package's script ran and saw %q", got)
	}
	// Without the key the same script does run, so the test would see it.
	if err := os.RemoveAll(filepath.Join(h.Cwd, "node_modules")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	plain := exec.CommandContext(ctx, npm, install...)
	plain.Dir = h.Cwd
	if out, err := plain.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := os.Stat(seen); err != nil {
		t.Errorf("the script doesn't run without the key either: %v", err)
	}
}
