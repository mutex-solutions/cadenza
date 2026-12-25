package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// After /clear the agent has a new session id in the same folder. It is
// another session: it hears how to ask before it adds to its earlier work,
// and with "Each other's work too" it needs no answer.
func TestANewSessionInTheSameFolderAsks(t *testing.T) {
	w := newWorld(t)
	w.login()
	ctx := context.Background()
	made, code := w.asIn("work", "before-clear", "post", "--title", "Plan", "plan.md")
	eq(t, "the first post: exit", code, 0)
	art := made["thread"].(string)

	_, code = w.asIn("work", "after-clear", "post", "--title", "Plan", "--artifact", art, "plan.md")
	said := w.stderr.String()
	eq(t, "the new session's post", []any{code != 0, strings.Contains(said, "cadenza open "+art+" --edit"), strings.Contains(said, "/clear")},
		[]any{true, true, true})
	mine, code := w.asIn("work", "after-clear", "artifacts")
	eq(t, "what it may continue", []any{code, mine["threads"]}, []any{0, any([]any{})})
	asked, code := w.asIn("work", "after-clear", "open", art, "--edit", "--reason", "I made this before /clear")
	eq(t, "asking to edit", []any{code, asked["status"]}, []any{spec.ExitWaiting, any(spec.OpenWaiting)})
	reqs, err := w.Permission.Requests(ctx, w.owner)
	must(t, err)
	eq(t, "how many cards", len(reqs.Requests), 1)
	must(t, w.Permission.DecideRequest(ctx, w.owner, reqs.Requests[0].ID, permissiondomain.DecisionAllowEdit))
	got, code := w.asIn("work", "after-clear", "open", art, "--edit")
	eq(t, "after Allow editing", []any{code, got["status"], got["can_edit"]}, []any{spec.ExitOK, any(spec.OpenEditable), true})
	two, code := w.asIn("work", "after-clear", "post", "--title", "Plan", "--artifact", art, "plan.md")
	eq(t, "its version", []any{code, two["version"]}, []any{0, float64(2)})

	// A third session, with each other's work on: no card, no waiting.
	_, err = w.Permission.SetAgentsEdit(ctx, w.owner, string(permissiondomain.AgentsEditEachOther))
	must(t, err)
	got, code = w.asIn("work", "third", "open", art, "--edit")
	eq(t, "with each other's work on", []any{code, got["status"], got["can_edit"]}, []any{spec.ExitOK, any(spec.OpenEditable), true})
	three, code := w.asIn("work", "third", "post", "--title", "Plan", "--artifact", art, "plan.md")
	eq(t, "the third session's version", []any{code, three["version"]}, []any{0, float64(3)})
	reqs, err = w.Permission.Requests(ctx, w.owner)
	must(t, err)
	eq(t, "cards waiting", len(reqs.Requests), 0)
	v, err := w.Library.ThreadView(ctx, w.owner, art)
	must(t, err)
	eq(t, "how many versions", len(v.Posts), 3)
}

// With "Each other's work too", a new session after /clear edits without
// asking, but it has seen nothing: what the session before it opened or
// posted in the same folder does not count as seen.
func TestANewSessionInTheSameFolderOpensBeforeItPosts(t *testing.T) {
	w := newWorld(t)
	w.login()
	_, err := w.Permission.SetAgentsEdit(context.Background(), w.owner, string(permissiondomain.AgentsEditEachOther))
	must(t, err)
	made, code := w.asIn("work", "before-clear", "post", "--title", "Plan", "plan.md")
	eq(t, "the first post: exit", code, 0)
	art := made["thread"].(string)
	if out, code := w.asIn("work", "after-clear", "post", "--title", "Plan", "--artifact", art, "plan.md"); code == 0 {
		t.Fatalf("a session that never opened the artifact added version %v to it", out["version"])
	}
	_, code = w.asIn("work", "after-clear", "open", art)
	eq(t, "opening it: exit", code, 0)
	_, code = w.asIn("work", "after-clear", "post", "--title", "Plan", "--artifact", art, "plan.md")
	eq(t, "the post after opening it: exit", code, 0)
}
