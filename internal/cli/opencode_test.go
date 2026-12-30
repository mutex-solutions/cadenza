// `cadenza setup` and the OpenCode plugin: installed only where OpenCode is,
// once, checked, removed, and never over someone else's file.

package cli

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

const opencodePluginFile = "home/.config/opencode/plugins/cadenza.js"

func TestSetupInstallsTheOpencodePlugin(t *testing.T) {
	m := newMachine(t)
	m.write("home/.config/opencode/opencode.json", "{}")
	out := m.mustRun("1.2.3", "setup")
	if out["opencode_plugin"] != m.path(opencodePluginFile) || !strings.Contains(out["next"].(string), "quit OpenCode") {
		t.Fatalf("setup: %v", out)
	}
	body := m.read(opencodePluginFile)
	if !strings.Contains(body, `"shell.env"`) || !strings.Contains(body, "output.env."+opencodeSessionEnv+" = input.sessionID") {
		t.Fatalf("plugin:\n%s", body)
	}
	before := m.snapshot()
	m.mustRun("1.2.3", "setup")
	for p, was := range before {
		if now := m.snapshot()[p]; now != was {
			t.Errorf("a second setup changed %s", p)
		}
	}
	if v := m.mustRun("1.2.3", "setup", "--check"); v["ok"] != true {
		t.Fatalf("check: %v", v)
	}
	m.mustRun("1.2.3", "setup", "--remove", "--agent", "opencode")
	if m.exists(opencodePluginFile) || !m.exists("home/.config/opencode/opencode.json") {
		t.Fatal("remove takes the plugin and nothing else of OpenCode's")
	}
}

func TestSetupChecksTheOpencodePlugin(t *testing.T) {
	m := newMachine(t)
	m.mustRun("1.2.3", "setup")
	if m.exists("home/.config/opencode") {
		t.Fatal("setup made a folder for an OpenCode that is not here")
	}
	if v := m.mustRun("1.2.3", "setup", "--check"); v["ok"] != true {
		t.Fatalf("no OpenCode, nothing to fix: %v", v)
	}
	m.write("home/.config/opencode/opencode.json", "{}")
	out, _, code := m.run("1.2.3", "setup", "--check")
	if code != spec.ExitError || !strings.Contains(out, `"form":"plugin"`) || !strings.Contains(out, `"fixes":["cadenza setup --agent opencode"]`) {
		t.Fatalf("OpenCode came later: exit %d %s", code, out)
	}
	m.write(opencodePluginFile, opencodePluginMark+" (older)\n")
	if out, _, _ := m.run("1.2.3", "setup", "--check"); !strings.Contains(out, `"status":"stale"`) {
		t.Fatalf("an older plugin: %s", out)
	}
	m.run("1.3.0", "version")
	if m.read(opencodePluginFile) != opencodePlugin {
		t.Fatal("an upgrade refreshes the plugin")
	}
}

func TestSetupLeavesAnotherOpencodePluginAlone(t *testing.T) {
	const theirs = "export const Mine = async () => ({})\n"
	m := newMachine(t)
	m.write(opencodePluginFile, theirs)
	out := m.mustRun("1.2.3", "setup")
	if p, _ := out["problems"].([]any); len(p) != 1 || !strings.Contains(p[0].(string), "not one Cadenza wrote") {
		t.Fatalf("setup: %v", out)
	}
	check, _, code := m.run("1.2.3", "setup", "--check")
	if code != spec.ExitError || !strings.Contains(check, `"status":"not ours"`) || !strings.Contains(check, inJSON("move "+inCommand(t, m.path(opencodePluginFile))+" away")) {
		t.Fatalf("check: %d %s", code, check)
	}
	m.mustRun("1.2.3", "setup", "--remove")
	if m.read(opencodePluginFile) != theirs {
		t.Fatal("their plugin changed")
	}
}

func TestOpencodePluginGoesWhereOpencodeLooks(t *testing.T) {
	m := newMachine(t)
	env := map[string]string{"OPENCODE": "1", "XDG_CONFIG_HOME": m.path("xdg")}
	if _, errOut, code := m.runEnv(env, "1.2.3", "setup", "--agent", "opencode"); code != 0 || !m.exists("xdg/opencode/plugins/cadenza.js") {
		t.Fatalf("XDG_CONFIG_HOME: %d %s", code, errOut)
	}
	m.write("work/.opencode/opencode.json", "{}")
	m.mustRun("1.2.3", "setup", "--project", "--agent", "opencode")
	if !m.exists("work/.opencode/plugins/cadenza.js") || m.exists("home/.config/opencode") {
		t.Fatal("--project installs in the project only")
	}
	if out := newMachine(t).mustRun("1.2.3", "setup", "--agent", "opencode"); !strings.Contains(out["opencode_plugin"].(string), "not installed") {
		t.Fatalf("asked for, but no OpenCode: %v", out)
	}
}
