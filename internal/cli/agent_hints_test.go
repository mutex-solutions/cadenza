package cli

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// --help names what an agent otherwise has to guess.
func TestHelpSaysWhatAgentsHadToGuess(t *testing.T) {
	h := newCLIHarness(t)
	for command, wants := range map[string][]string{
		"wait":  {"a post with questions (p_…)", "says answered, dismissed or withdrawn"},
		"share": {"Status invited"},
		"post":  {`"page/block" when the post has pages`},
		"ask":   {"page/block on pages"},
		"hosts": {"only your human can add a place"},
	} {
		out, _, _ := h.run(command, "--help")
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("%s --help lacks %q:\n%s", command, want, out)
			}
		}
	}
}

// Don't allow leaves an agent that could read the artifact anyway reading it.
// It hears that editing was not allowed, not a choice its human didn't make.
func TestDontAllowIsNotCalledViewOnly(t *testing.T) {
	w := newWorld(t)
	w.login()
	made, _ := w.as("maker", "post", "--title", "Plan", "plan.md")
	art := made["thread"].(string)
	w.as("other", "open", art, "--edit")
	reqs, err := w.Permission.Requests(t.Context(), w.owner)
	must(t, err)
	must(t, w.Permission.DecideRequest(t.Context(), w.owner, reqs.Requests[0].ID, permissiondomain.DecisionDeny))
	_, code := w.as("other", "open", art, "--edit")
	said := w.stderr.String()
	if code != spec.ExitNotAllowed || strings.Contains(said, "View only") || !strings.Contains(said, "didn't allow editing") {
		t.Fatalf("exit %d: %s", code, said)
	}
}

// Advice fits the command: nothing about posting when it was share, archive
// or withdraw, and an id the CLI doesn't know is not called a question.
func TestAdviceFitsTheCommand(t *testing.T) {
	w := newWorld(t)
	w.login()
	made, _ := w.as("maker", "post", "--title", "Plan", "plan.md")
	art := made["thread"].(string)
	must(t, w.Permission.SetArtifactAccess(t.Context(), w.owner, art, permission.ArtifactAccessInput{Rule: permissiondomain.RuleOwnerOnly}))
	for _, args := range [][]string{{"share", art, "--to-person", "@bao"}, {"archive", art}} {
		w.as("other", args...)
		if said := w.stderr.String(); !strings.Contains(said, "cadenza open "+art) || strings.Contains(said, "post without") {
			t.Errorf("%v: %s", args, said)
		}
	}
	w.as("other", "withdraw", "p_unknown")
	if said := w.stderr.String(); strings.Contains(said, "uestion p_unknown") || !strings.Contains(said, "p_unknown is no question this session asked, nor a post it asked on") {
		t.Errorf("withdraw: %s", said)
	}
}
