package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// stopMeanwhile runs meanwhile in a stop that has written nothing but the
// address.
type stopMeanwhile struct {
	account.Store
	meanwhile func()
}

func (s stopMeanwhile) InTx(ctx context.Context, fn func(account.Repo) error) error {
	return s.Store.InTx(ctx, func(r account.Repo) error { return fn(stopMeanwhileRepo{Repo: r, meanwhile: s.meanwhile}) })
}

type stopMeanwhileRepo struct {
	account.Repo
	meanwhile func()
}

func (r stopMeanwhileRepo) AddInviteStop(ctx context.Context, email string, at time.Time) error {
	err := r.Repo.AddInviteStop(ctx, email, at)
	r.meanwhile()
	return err
}

// Allowing invites waits for a stop of the same address that is under way:
// what is sent once they are allowed stays open.
func TestAllowingInvitesWaitsForAStop(t *testing.T) {
	at := time.UnixMilli(1_800_000_000_000)
	s, ctx := openInviting(t, at), t.Context()
	const email = "bo@x.dev"
	bo := kernel.OwnerID("o_bo")
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: bo, Email: email, Role: account.RoleMember, CreatedAt: at}))
	service := func(st account.Store) *account.Service {
		return account.NewService(account.Deps{Store: st, Settings: s.Settings(), Bus: eventlog.NewBus(0), Mailer: quietMailer{}, Clock: kernel.NewFakeClock(at),
			Config: account.Config{ModeEnv: account.ModePublic, PublicURL: "https://cadenza.test"}})
	}
	plain := service(s.Account())
	must(t, plain.StopInvitesTo(ctx, email))

	invited := make(chan error, 1)
	stopping := service(stopMeanwhile{Store: s.Account(), meanwhile: func() {
		go func() {
			err := plain.AllowInvites(ctx, bo, email)
			if err == nil {
				err = s.Account().CreateInvite(ctx, &account.Invite{ID: "iv_bo", TokenHash: "bo", Email: email, Role: account.RoleMember, InvitedBy: sender,
					CreatedAt: at, ExpiresAt: at.Add(time.Hour)})
			}
			invited <- err
		}()
		if !waitsOrEnds(ctx, t, s, invited) {
			t.Error("invites were allowed in the middle of a stop")
		}
	}})
	must(t, stopping.StopInvitesTo(ctx, email))
	must(t, <-invited)
	if stopped, err := plain.InvitesStopped(ctx, email); err != nil || stopped {
		t.Errorf("stopped %v %v after they were allowed", stopped, err)
	}
	inv, err := s.Account().GetInviteByToken(ctx, "bo")
	must(t, err)
	if inv.ClosedAt != nil {
		t.Error("the stop ended an invite that was sent after invites were allowed")
	}
}
