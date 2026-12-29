package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// An account whose suspension has committed accepts nothing by link, also
// before the service has read of it.
func TestASuspendedAccountAcceptsNoLink(t *testing.T) {
	p := hereOnly(t)
	copied := p.link(t, sharing.CopyLinkInput{})
	link, err := p.Sharing.MakeShareLink(ctx, p.ana, p.artifact, sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-0001"})
	must(t, err)
	now := p.Clock.Now()
	_, err = p.Store.Account().SetSuspended(ctx, p.bao, &now)
	must(t, err)
	p.refused(t, p.bao, copied.Link, kernel.KindForbidden, "", "a copy by link")
	_, err = p.Sharing.AcceptShareLink(ctx, p.bao, slugOf(link.Address), "")
	wantKind(t, err, kernel.KindForbidden, "a share link")
	_, err = p.Store.Account().SetSuspended(ctx, p.bao, nil)
	must(t, err)
	p.accept(t, p.bao, copied.Link)
	_, err = p.Sharing.AcceptShareLink(ctx, p.bao, slugOf(link.Address), "")
	must(t, err)
}
