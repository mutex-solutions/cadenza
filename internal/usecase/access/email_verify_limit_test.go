package access_test

import (
	"context"
	"testing"
	"time"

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

// meanwhileSignin is an environment whose sign-in runs on a meanwhileStore.
func meanwhileSignin(t *testing.T) (*signinEnv, *meanwhileStore, *access.Signin) {
	e := newSigninEnv(t)
	store := &meanwhileStore{Store: e.Store.Access()}
	return e, store, access.NewSignin(access.SigninDeps{Store: store, Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail, BaseURL: origin,
		Gate: e.Accounts, Invites: e.Accounts})
}

// The emails that check a new address go to one the caller chose, so requests
// sent at once must not get more of them than one after the other.
func TestAddressChecksSentAtOnceStayWithinTheLimit(t *testing.T) {
	e, store, sg := meanwhileSignin(t)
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

// Sending the email again counts before it is sent, too.
func TestResendsSentAtOnceStayWithinTheLimit(t *testing.T) {
	e, store, sg := meanwhileSignin(t)
	must(t, sg.SetEmail(ctx, e.owner.Owner, "a@example.com"))
	must(t, sg.ResendVerification(ctx, e.owner.Owner))
	var other error
	store.meanwhile = func() { other = sg.ResendVerification(ctx, e.owner.Owner) }
	must(t, sg.ResendVerification(ctx, e.owner.Owner))
	wantKind(t, other, kernel.KindRateLimited)
}

// A refusal gives back the email it counted, not one counted after its ten
// minutes were over.
func TestALateRefusalGivesNothingBackToTheNextWindow(t *testing.T) {
	e, store, sg := meanwhileSignin(t)
	must(t, e.Store.Access().CreateSigninAccount(ctx, &access.Account{ID: "o_other", Email: "taken@example.com", Role: access.AccountMember,
		CreatedAt: e.Clock.Now()}))
	must(t, sg.SetEmail(ctx, e.owner.Owner, "a@example.com"))
	e.Clock.Advance(10*time.Minute - time.Millisecond)
	store.meanwhile = func() {
		e.Clock.Advance(2 * time.Millisecond)
		for range 3 {
			must(t, sg.ResendVerification(ctx, e.owner.Owner))
		}
	}
	wantKind(t, sg.SetEmail(ctx, e.owner.Owner, "taken@example.com"), kernel.KindConflict)
	wantKind(t, sg.ResendVerification(ctx, e.owner.Owner), kernel.KindRateLimited)
}
