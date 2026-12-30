package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestSignedOutInvitesAndLinksKeepTheSendersName(t *testing.T) {
	f := setup(t)
	p, err := f.Store.Sharing().GetProfile(ctx, f.ana)
	must(t, err)
	p.Name = "First"
	must(t, f.Store.Sharing().SaveProfile(ctx, p))
	f.send(t, "new@example.org")
	f.Sharing.FinishMail()
	invite := tokenIn(t, f.Mail.Last().Text)
	link := f.opening(t, sharing.ShareLinkInput{})
	p.Name = "Later"
	must(t, f.Store.Sharing().SaveProfile(ctx, p))
	i, err := f.Sharing.LookInvite(ctx, "", invite)
	must(t, err)
	l, err := f.Sharing.LookShareLink(ctx, "", link.Address)
	must(t, err)
	signed, err := f.Sharing.LookShareLink(ctx, f.chi, link.Address)
	must(t, err)
	if i.From.Name != "First" || l.From.Name != "First" || signed.From.Name != "Later" {
		t.Errorf("invite %q, link %q, signed in %q", i.From.Name, l.From.Name, signed.From.Name)
	}
}
