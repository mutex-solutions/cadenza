package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The library page and its search name the sender of a copy as Shared with
// you does: who blocked the reader and took another handle since keeps it.
func TestTheLibraryNamesASenderByTheHandleTheReaderKnows(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.ana, string(f.bao), true))
	for range 2 {
		_, err := f.Sharing.Send(ctx, f.bao, f.work(t, f.bao), sharing.SendInput{To: "@ana"})
		must(t, err)
	}
	check := func(when, want string) {
		t.Helper()
		first, err := f.Library.Library(ctx, f.ana, library.Query{Who: "shared", Limit: 1})
		must(t, err)
		for name, q := range map[string]library.Query{"the first page": {}, "a later page": {Who: "shared", Cursor: first.Next}, "a search": {Q: "work"}} {
			page, err := f.Library.Library(ctx, f.ana, q)
			must(t, err)
			named := 0
			for _, it := range page.Items {
				if it.From == nil {
					continue
				}
				if named++; it.From.Handle != want {
					t.Errorf("%s, %s: from @%s, want @%s", when, name, it.From.Handle, want)
				}
			}
			if named == 0 {
				t.Errorf("%s, %s: no copy of Bao's", when, name)
			}
		}
	}
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	check("after the block", "bao")
	must(t, f.choose(f.bao, "quiet.place"))
	check("after the new handle", "bao")
	if got := f.shared(t, f.ana)[0]; got.State != sharingdomain.ShareAccepted || got.From.Handle != "bao" {
		t.Errorf("Shared with you: %+v", got)
	}
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), false))
	check("once unblocked", "quiet.place")
}
