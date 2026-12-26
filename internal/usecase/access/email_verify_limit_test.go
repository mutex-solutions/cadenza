package access_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// meanwhileStore runs meanwhile once, right after its next transaction: what
// other requests do before the one that made it goes on.
type meanwhileStore struct {
	access.Store
	meanwhile func()
}

func (s *meanwhileStore) InTx(ctx context.Context, fn func(access.Repo) error) error {
	err := s.Store.InTx(ctx, fn)
	if f := s.meanwhile; f != nil {
		s.meanwhile = nil
		f()
	}
	return err
}

// The emails that check a new address go to one the caller chose, so requests
// sent at once must not get more of them than one after the other.
func TestAddressChecksSentAtOnceStayWithinTheLimit(t *testing.T) {
	e := newSigninEnv(t)
	store := &meanwhileStore{Store: e.Store.Access()}
	sg := access.NewSignin(access.SigninDeps{Store: store, Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail, BaseURL: origin,
		Gate: e.Accounts, Invites: e.Accounts})
	set := func(addr string) error { return sg.SetEmail(ctx, e.owner.Owner, addr) }
	must(t, set("a@example.com"))
	var refused []error
	store.meanwhile = func() {
		refused = append(refused, set("c@example.com"), set("d@example.com"), sg.ResendVerification(ctx, e.owner.Owner))
	}
	must(t, set("b@example.com"))
	if len(refused) != 3 {
		t.Fatal("nothing ran in between")
	}
	must(t, refused[0])
	wantKind(t, refused[1], kernel.KindRateLimited)
	wantKind(t, refused[2], kernel.KindRateLimited)
}

// A change that is refused sends nothing, so it doesn't use up the limit.
func TestARefusedAddressDoesNotCount(t *testing.T) {
	e := newSigninEnv(t)
	must(t, e.Store.Access().CreateSigninAccount(ctx, &access.Account{ID: "o_other", Email: "taken@example.com", Role: access.AccountMember,
		CreatedAt: e.Clock.Now()}))
	for range 4 {
		wantKind(t, e.sg.SetEmail(ctx, e.owner.Owner, "taken@example.com"), kernel.KindConflict)
	}
	must(t, e.sg.SetEmail(ctx, e.owner.Owner, "free@example.com"))
}
