package notify_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// replyReads counts how often all replies of an artifact are read.
type replyReads struct {
	library.Store
	n int
}

func (s *replyReads) ListReplies(ctx context.Context, owner kernel.OwnerID, id string) ([]library.Reply, error) {
	s.n++
	return s.Store.ListReplies(ctx, owner, id)
}

// Several comments sent together are news once, and to know which of them
// speaks nobody reads all that was ever said there.
func TestOneReplySpeaksForASendWithoutReadingThemAll(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleEdit)
	x, err := w.Library.Resolve(ctx, library.Caller{Account: w.mai}, w.plan, librarydomain.RoleEdit)
	noErr(t, err)
	posts, err := w.Store.Library().ListPosts(ctx, w.ana, w.plan)
	noErr(t, err)
	comment := library.QueuedComment{PostID: posts[0].ID, Kind: librarydomain.ReplyNote, Text: "good"}
	sent, err := w.Library.SendAnswersAs(ctx, x, library.SendAnswersInput{SendID: "send-0001", Comments: []library.QueuedComment{comment, comment, comment}})
	noErr(t, err)
	s := &replyReads{Store: w.Store.Library()}
	lib := library.NewService(library.Deps{Store: s, Files: w.Files, Templates: w.Catalog, Renderer: testkit.Markdown{},
		Clock: w.Clock, Publisher: w.Bus, Permissions: w.Permission, Sessions: w.Access, BaseURL: w.BaseURL})
	for i, r := range sent.Replies {
		info, err := lib.Describe(ctx, eventlogdomain.Event{Owner: w.ana, Kind: eventlogdomain.EventReplyAdded, ThreadID: w.plan, RefID: r.ReplyID})
		noErr(t, err)
		if speaks := info.Did != ""; speaks != (i == 0) {
			t.Errorf("comment %d of the send speaks for it: %v", i+1, speaks)
		}
	}
	if s.n != 0 {
		t.Errorf("all replies of the artifact were read %d times for a send of %d", s.n, len(sent.Replies))
	}
}
