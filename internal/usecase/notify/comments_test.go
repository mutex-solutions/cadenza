package notify_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestOnlyCommentsQuietComments(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleEdit)
	w.phone(t, w.ana, "ana")
	sub := w.Bus.SubscribeTo(w.ana, 100)
	defer sub.Close()
	w.post(t, w.plan, "Plan")
	drain(t, w.Env, sub)
	posts, err := w.Store.Library().ListPosts(ctx, w.ana, w.plan)
	noErr(t, err)
	got := w.anasPhone(t, false, func(x library.Reach) {
		for range 2 {
			_, err := w.Library.AddReplyAs(ctx, x, library.ReplyInput{PostID: posts[len(posts)-1].ID, Kind: librarydomain.ReplyNote, Text: "hm"})
			noErr(t, err)
		}
	})
	if len(got) != 1 || !strings.Contains(got[0], "commented") {
		t.Fatalf("comments after post: %v", got)
	}
}
