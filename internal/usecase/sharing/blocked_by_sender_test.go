package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// wantBlocked is the answer to sending something to somebody the sender blocked.
func wantBlocked(t *testing.T, err error, what string) {
	t.Helper()
	wantKind(t, err, kernel.KindConflict, what)
	if err != nil && !strings.Contains(err.Error(), "you blocked this person") {
		t.Errorf("%s: %v", what, err)
	}
}

// Nobody sends a copy to a person they blocked, or shows them a page: by
// @name they are told why, by email the answer is the one everybody gets.
func TestNothingIsSentToAPersonTheSenderBlocked(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		page := p.make(t, sharing.PublishInput{})
		must(t, p.Sharing.Block(ctx, p.ana, string(p.bao), true))
		_, err := p.sendTo("@bao", p.artifact)
		wantBlocked(t, err, "a copy")
		_, err = p.svc.TellPage(ctx, p.ana, page.ID, sharing.PageTellInput{To: "@bao"})
		wantBlocked(t, err, "a page")
		_, err = p.sendTo("bao@example.com", p.artifact)
		must(t, err)
		_, err = p.svc.TellPage(ctx, p.ana, page.ID, sharing.PageTellInput{To: "bao@example.com"})
		must(t, err)
		if got := p.shared(t, p.bao); len(got) != 0 {
			t.Errorf("the blocked person was sent %+v", got)
		}
		must(t, p.Sharing.Block(ctx, p.ana, string(p.bao), false))
		_, err = p.sendTo("@bao", p.artifact)
		must(t, err)
		if got := p.shared(t, p.bao); len(got) != 1 {
			t.Errorf("after unblocking they have %+v", got)
		}
	})
}

// What was sent before the block stays.
func TestCopiesFromBeforeTheSendersBlockStay(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	id := f.shared(t, f.bao)[0].ID
	_, err := f.Sharing.Decide(ctx, f.bao, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	must(t, f.Sharing.Block(ctx, f.ana, string(f.bao), true))
	if got := f.shared(t, f.bao); len(got) != 1 || got[0].ID != id {
		t.Errorf("after the block they have %+v", got)
	}
}
