package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Whether somebody wrote a note's title, or the server took it from the text:
// the words alone don't say it when the first line reads the same.

// titled is what the owner's apps are told: "yes", "no", or "" for nothing.
func (n *notes) titled(t *testing.T) string {
	t.Helper()
	v, err := n.Library.ThreadView(ctx, n.owner, n.art)
	mustOK(t, err)
	switch {
	case v.Titled == nil:
		return ""
	case *v.Titled:
		return "yes"
	}
	return "no"
}

func (n *notes) agentWrites(t *testing.T, body string, base int) {
	t.Helper()
	_, err := n.post(n.ed, body, base)
	mustOK(t, err)
}

func TestAnAgentsVersionKeepsWhoWroteTheTitle(t *testing.T) {
	for title, want := range map[string]string{"Plan": "yes", "": "no"} {
		t.Run("title "+title, func(t *testing.T) {
			n := setupNotes(t)
			n.typed(t, title, "Plan\nmilk")
			n.rest(t, library.KeepAfter)
			same(t, "the note is called Plan", []any{n.title(t), n.titled(t)}, []any{"Plan", want})
			n.allowEdit(t, n.ed)
			n.agentWrites(t, "Plan\nmilk\neggs", 1)
			same(t, "after the agent's line", []any{n.title(t), n.titled(t)}, []any{"Plan", want})
			n.agentWrites(t, "milk\neggs", 2)
			same(t, "after the agent deleted the first line", []any{n.title(t), n.titled(t)}, []any{"Plan", want})
			d, err := n.Library.Draft(ctx, n.owner, n.draft)
			mustOK(t, err)
			same(t, "the draft the owner goes on in", []any{d.Title, d.Body, d.Dirty}, []any{title, "milk\neggs", false})
		})
	}
}

func TestATitleIsTheOwnersOnceTheyRename(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "", "Plan\nmilk")
	same(t, "a new note's text waits", n.dirty(t), true)
	n.rest(t, library.KeepAfter)
	mustOK(t, n.Library.Rename(ctx, n.owner, n.art, "Weekend"))
	same(t, "after the rename", []any{n.title(t), n.titled(t)}, []any{"Weekend", "yes"})
	d, err := n.Library.Draft(ctx, n.owner, n.draft)
	mustOK(t, err)
	n.rev = d.Revision
	n.typed(t, "", "Plan\nmilk")
	same(t, "while text waits, nothing is said", n.titled(t), "")
}

func TestAVersionPutBackBringsAWrittenTitleBack(t *testing.T) {
	for title, want := range map[string]string{"Weekend": "yes", "": "no"} {
		t.Run("title "+title, func(t *testing.T) {
			n := setupNotes(t)
			n.typed(t, title, "Plan")
			n.rest(t, library.KeepAfter)
			n.typed(t, "", "Shopping")
			n.rest(t, library.KeepAfter)
			_, err := n.Library.PutBack(ctx, n.owner, n.art, library.PutBackInput{Version: 1, BaseVersion: 2})
			mustOK(t, err)
			d, err := n.Library.Draft(ctx, n.owner, n.draft)
			mustOK(t, err)
			same(t, "the title and who wrote it", []any{d.Title, n.titled(t)}, []any{title, want})
		})
	}
}

func TestAPublishedNoteHasAWrittenTitle(t *testing.T) {
	n := setupNotes(t)
	d, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{Title: "Plan", Body: "Plan\nmilk"})
	mustOK(t, err)
	out, err := n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision})
	mustOK(t, err)
	n.art = out.ArtifactID
	same(t, "an older app's Publish", n.titled(t), "yes")
}
