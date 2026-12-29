package account_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// With fair use off an invite link has no daily limit, as an invitation by
// email has none.
func TestInviteLinksFollowFairUse(t *testing.T) {
	for _, off := range []bool{false, true} {
		e := testkit.New(t)
		owner, _ := e.Public(t)
		svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Mailer: e.Mail, Clock: e.Clock,
			Config: account.Config{PublicURL: e.BaseURL, InvitesPerDay: 3, FairUseOff: off}})
		must(t, svc.Load(ctx))
		_, err := svc.NewInviteLink(ctx, owner, e.BaseURL, account.InviteLinkInput{People: 4})
		if off {
			must(t, err)
			_, err = svc.NewInviteLink(ctx, owner, e.BaseURL, account.InviteLinkInput{People: 1_000_001})
			wantKind(t, err, kernel.KindInvalid, "more people than one link takes")
			continue
		}
		wantKind(t, err, kernel.KindForbidden, "more people than the day allows")
	}
}
