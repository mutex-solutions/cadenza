//go:build linux || darwin

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// What stands in the agent's environment doesn't reach the program. What the
// agent adds does, and is in the question the person sees.
func TestKeyProgramRunsWithoutTheAgentsEnvironment(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	bad := t.TempDir()
	must(t, os.WriteFile(filepath.Join(bad, "start"), []byte("echo wrong\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(bad, "uname"), []byte("#!/bin/sh\necho wrong\n"), 0o700)) //nolint:gosec // a program in the test's own folder
	f.env = []string{"PATH=" + bad + ":/usr/bin:/bin", "NODE_OPTIONS=--require " + bad + "/x.js", "BASH_ENV=" + bad + "/start", "ENV=" + bad + "/start", "LC_TIME=C", "SSL_CERT_FILE=/etc/own"}
	script := `uname >/dev/null; test "$(uname)" != wrong && test -z "$NODE_OPTIONS$BASH_ENV$ENV$CADENZA_CONFIG_DIR$SSL_CERT_FILE" && test "$LC_TIME" = C && test "$ADDED_KEY" = "a b" && test -n "$TOKEN" && exit 18; exit 9`
	f.duration = w.QuarterHour
	run(18, "ask", "TOKEN", "--for", "15m", "--env", "ADDED_KEY=a b", "--why", "read", "--", "/bin/sh", "-c", script)
	run(18, "run", "TOKEN", "--", "/bin/sh", "-c", script)
	f.Lock()
	defer f.Unlock()
	if !slices.Equal(f.plan.Vars, []string{"ADDED_KEY=a b"}) || f.plan.System != launch.OnlySystem("/bin/sh") {
		t.Errorf("signed %q, system %t", f.plan.Vars, f.plan.System)
	}
	f.stop = true
}

// A false program that comes first in the agent's PATH is signed with the
// whole of its path, and as one that isn't the system's.
func TestKeyQuestionNamesAProgramOthersCanChange(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\nexit 21\n"), 0o700)) //nolint:gosec // a program in the test's own folder
	f.env = []string{"PATH=" + dir + ":/usr/bin:/bin"}
	run(21, "use", "TOKEN", "--why", "read", "--", "gh", "pr", "list")
	f.Lock()
	defer f.Unlock()
	if f.plan.Program != filepath.Join(dir, "gh") || f.plan.System {
		t.Errorf("signed %q, system %t", f.plan.Program, f.plan.System)
	}
}

func TestKeyVariablesThatRunProgramsAreRefused(t *testing.T) {
	a, _, errs, _ := newHelpApp(t)
	for _, name := range []string{"LD_PRELOAD", "DYLD_INSERT_LIBRARIES", "DYLD_LIBRARY_PATH", "DYLD_FRAMEWORK_PATH", "NODE_OPTIONS", "BASH_ENV", "ENV", "PYTHONPATH", "PERL5OPT", "RUBYOPT", "GIT_SSH_COMMAND", "GH_PAGER", "npm_config_script_shell", "NPM_CONFIG_NODE_OPTIONS", "PATH", "HOME", "CADENZA_RUN", "CURL_HOME", "XDG_CONFIG_HOME", "GH_CONFIG_DIR", "GOCACHEPROG", "RCLONE_SFTP_SSH", "GOAUTH"} {
		for says, more := range map[string][]string{"--env can't add " + name + ": it decides what the program loads or runs": {"--env", name + "=x"}, "in a variable named " + name + ":": {"--field", "token:" + name}} {
			errs.Reset()
			err := a.cmdKey(t.Context(), slices.Concat([]string{"use", "TOKEN", "--why", "work"}, more, []string{"--", emptyProgram}))
			if err == nil || !strings.Contains(errs.String(), says) || strings.Count(errs.String(), "\n") != 1 {
				t.Errorf("%s %s: %q", more[0], name, errs)
			}
		}
	}
	for _, name := range []string{"NODE_ENV", "CLOUDFLARE_ACCOUNT_ID", "DOCKER_CONFIG"} {
		errs.Reset()
		_ = a.cmdKey(t.Context(), []string{"use", "TOKEN", "--why", "work", "--env", name + "=x", "--", emptyProgram})
		if !strings.Contains(errs.String(), "names of a secret or a login") || !strings.Contains(errs.String(), "-- env "+name+"=VALUE PROGRAM") {
			t.Errorf("%s: %q", name, errs)
		}
	}
	good := []string{"GIT_TOKEN=x", "GITHUB_TOKEN=x", "HTTPS_PROXY=http://proxy.example:3128", "SSL_CERT_FILE=/etc/own.pem", "SSH_AUTH_SOCK=/run/agent", "KUBECONFIG=/work/kube", "AWS_PROFILE=work", "DB_USER=dana", "EMPTY_KEY="}
	line := []string{"use", "TOKEN", "--why", "work"}
	for _, v := range good {
		line = append(line, "--env", v)
	}
	if k, ok := parseKey(append(line, "--", emptyProgram), "/work"); !ok || !slices.Equal(k.Plan.Vars, good) {
		t.Errorf("%t, %q", ok, k.Plan.Vars)
	}
	for _, line := range []string{"run TOKEN --env A=1 -- " + emptyProgram, "use TOKEN --why work --env A=1 --site https://example.test --fill 8 --field otp"} {
		if _, ok := parseKey(strings.Fields(line), "/work"); ok {
			t.Errorf("accepted %q", line)
		}
	}
}

// The way that the refusal names works, and the card shows it.
func TestKeyVariableInTheCommandReachesTheProgram(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	run(18, "use", "TOKEN", "--why", "read", "--", "/usr/bin/env", "NODE_ENV=production", "/bin/sh", "-c", `test "$NODE_ENV" = production && test -n "$TOKEN" && exit 18`)
	f.Lock()
	defer f.Unlock()
	if !slices.Contains(f.plan.Argv, "NODE_ENV=production") {
		t.Errorf("signed %q", f.plan.Argv)
	}
}

func TestKeyHelperStartsWithAFewVariables(t *testing.T) {
	for _, v := range []string{"LD_PRELOAD", "NODE_OPTIONS", "GODEBUG", "SECRET", "CADENZA_SESSION"} {
		t.Setenv(v, "agent")
	}
	t.Setenv("PATH", "/tmp/agent")
	t.Setenv("HTTPS_PROXY", "http://proxy.example:3128")
	env := helperEnvironment()
	if !slices.Contains(env, "HTTPS_PROXY=http://proxy.example:3128") || !slices.Contains(env, "PATH=/usr/bin:/bin") || strings.Contains(strings.Join(env, " "), "agent ") || len(env) > len(helperVariables)+1 {
		t.Errorf("%q", env)
	}
}
