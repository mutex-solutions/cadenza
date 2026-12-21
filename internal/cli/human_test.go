package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// People get sentences, not JSON; --json keeps the JSON output.
func TestHumanOutputForPairingAndSetup(t *testing.T) {
	var b bytes.Buffer
	if err := human(&b, map[string]string{"paired": "vm2", "server": "http://192.168.1.20:24411", "next": "run `cadenza setup` to teach your agents to use Cadenza"}); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	for _, want := range []string{"✓ Paired this computer as vm2 with http://192.168.1.20:24411.", "Next: Run `cadenza setup` to teach your agents to use Cadenza."} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "{") {
		t.Fatalf("JSON leaked into human output:\n%s", got)
	}
	b.Reset()
	_ = human(&b, map[string]any{"guide": "/home/me/.config/cadenza/cadenza.md", "installed": map[string]string{"claude-code": "/repo/.claude/skills/cadenza/SKILL.md"}, "version": "0.2.9", "changed_files": 2})
	if !strings.HasPrefix(b.String(), "✓ Installed the Cadenza guide for your agents.") || !strings.Contains(b.String(), "claude-code  /repo/.claude/skills/cadenza/SKILL.md") {
		t.Fatalf("setup:\n%s", b.String())
	}
}

func TestJSONFlagAnywhere(t *testing.T) {
	args, ok := takeJSONFlag([]string{"ask", "--json", "Ship?", "--choice", "yes"})
	if !ok || strings.Join(args, " ") != "ask Ship? --choice yes" {
		t.Fatalf("%v %v", args, ok)
	}
}

func TestHumanErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" }}
	a.fail(kernel.Conflict("this computer isn't paired").WithFix("run `cadenza login <server>`"))
	if !strings.HasPrefix(errOut.String(), "error: ") || strings.Contains(errOut.String(), "{") {
		t.Fatalf("stderr: %q", errOut.String())
	}
}

func TestHumanCallsAThreadAnArtifact(t *testing.T) {
	var b strings.Builder
	_ = human(&b, map[string]any{"thread": "t_1", "post": "p_1"})
	if !strings.Contains(b.String(), "Artifact") || strings.Contains(b.String(), "Thread") {
		t.Fatalf("output:\n%s", b.String())
	}
}

// cadenza status names the computer a CLI runs on; --json keeps the "machine" key.
func TestHumanCallsAMachineAComputer(t *testing.T) {
	var b strings.Builder
	_ = human(&b, map[string]any{"cli": "0.3.0", "machine": "vm2"})
	if !strings.Contains(b.String(), "This computer:") || strings.Contains(b.String(), "Machine") {
		t.Fatalf("output:\n%s", b.String())
	}
}
