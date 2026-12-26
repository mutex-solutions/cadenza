package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestRemovingOnThePageReachesAcceptedReaders(t *testing.T) {
	p := hereOnly(t)
	c := p.make(t, sharing.PublishInput{})
	p.tell(t, c.ID, "@bao")
	_, err := p.Sharing.Decide(ctx, p.bao, p.pages(t, p.bao)[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	before := p.told(t, p.bao, sharingdomain.EventCopyTakenBack)
	must(t, p.Sharing.RemovePublic(ctx, p.ana, slugOf(c.Link)))
	if n := p.told(t, p.bao, sharingdomain.EventCopyTakenBack) - before; n != 1 {
		t.Fatalf("accepted reader got %d removal events, want one", n)
	}
}

func TestUnpublishingAfterAnAdminRemovedThePageDoesNotCreditTheOwner(t *testing.T) {
	p := hereOnly(t)
	must(t, p.Accounts.SetRole(ctx, p.ana, p.chi, account.RoleAdmin))
	c := p.make(t, sharing.PublishInput{})
	must(t, p.Sharing.RemovePublic(ctx, p.chi, slugOf(c.Link)))
	before := p.words(t, p.svc, p.artifact)
	must(t, p.svc.RemoveCopy(ctx, p.ana, c.ID))
	wants(t, "trace after unpublishing an already removed page", p.words(t, p.svc, p.artifact), before)
}
