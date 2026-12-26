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
		"wait":  {"a post with questions (p_…)", "answered, dismissed, withdrawn or replaced"},
		"share": {"Status invited"},
		"post":  {`"page/block" when the post has pages`, "Ask at the page or block"},
		"ask":   {"page/block on pages", "Ask at the page or block"},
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

// Waiting on a post a newer version closed ends with exit 0 and the status
// replaced, as wait --help says; on its question it is exit 4.
func TestWaitOnAReplacedPost(t *testing.T) {
	w := newWorld(t)
	w.login()
	page := w.writeFile("a.html", []byte("<p>x"))
	first := w.mustRun("post", "--title", "Review", "--review", page)
	w.mustRun("post", "--title", "Round 2", "--artifact", first["thread"].(string), page)
	out, code := w.run("wait", first["post"].(string), "--timeout", "1s")
	if code != 0 || !strings.Contains(out, `"status":"replaced"`) {
		t.Errorf("the post: exit %d, %s", code, out)
	}
	out, code = w.run("wait", first["question"].(string), "--timeout", "1s")
	if code != spec.ExitReplaced || !strings.Contains(out, "replaced_by") {
		t.Errorf("the question: exit %d, %s", code, out)
	}
}
