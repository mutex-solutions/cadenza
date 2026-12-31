package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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

// Somebody without an account who opens a link or an invitation from before
// the sender's name was kept reads the name again after the upgrade.
func TestSignedOutReadersOfOldLinksAndInvitesSeeTheSendersName(t *testing.T) {
	l := setupLedger(t)
	p, err := l.Store.Sharing().GetProfile(ctx, l.ana)
	must(t, err)
	p.Name = "Ana  Lê"
	must(t, l.Store.Sharing().SaveProfile(ctx, p))
	l.send(t, "new@example.org")
	l.Sharing.FinishMail()
	invite := tokenIn(t, l.Mail.Last().Text)
	link := l.opening(t, sharing.ShareLinkInput{})
	l.exec(t, `UPDATE share_links SET sender_name = ''`)
	l.exec(t, `UPDATE share_invites SET sender_name = ''`)
	l.exec(t, `DELETE FROM schema_migrations WHERE version = 96`)
	must(t, sqlstore.Migrate(ctx, l.db, "sqlite"))
	i, err := l.Sharing.LookInvite(ctx, "", invite)
	must(t, err)
	s, err := l.Sharing.LookShareLink(ctx, "", link.Address)
	must(t, err)
	if i.From.Name != "Ana Lê" || s.From.Name != "Ana Lê" {
		t.Errorf("the invitation is from %q, the link from %q", i.From.Name, s.From.Name)
	}
}

func TestStrangersSeeNoAddressInTheSender(t *testing.T) {
	f := setup(t)
	r := f.Store.Sharing()
	p, err := r.GetProfile(ctx, f.ana)
	must(t, err)
	p.Name, p.Handle = "Ana of acme.example", "www.example.com"
	must(t, r.SaveProfile(ctx, p))
	f.send(t, "new@example.org")
	f.Sharing.FinishMail()
	invite := tokenIn(t, f.Mail.Last().Text)
	link := f.opening(t, sharing.ShareLinkInput{})
	for _, viewer := range []kernel.OwnerID{"", f.chi} {
		i, err := f.Sharing.LookInvite(ctx, viewer, invite)
		must(t, err)
		l, err := f.Sharing.LookShareLink(ctx, viewer, link.Address)
		must(t, err)
		for _, from := range []sharing.Person{i.From, l.From} {
			if from.Handle != "" || from.Name != "Someone on "+from.Server {
				t.Errorf("viewer %q sees %q @%s", viewer, from.Name, from.Handle)
			}
		}
	}
	must(t, r.AddContact(ctx, f.chi, f.ana, f.Clock.Now()))
	l, err := f.Sharing.LookShareLink(ctx, f.chi, link.Address)
	must(t, err)
	i, err := f.Sharing.LookInvite(ctx, f.chi, invite)
	must(t, err)
	if l.From.Name != p.Name || l.From.Handle != p.Handle || i.From.Handle != p.Handle {
		t.Errorf("contact sees %+v and %+v", l.From, i.From)
	}
}
