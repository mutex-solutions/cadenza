package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

const sender, invited = kernel.OwnerID("o_mai"), kernel.OwnerID("o_new")

// inviteUses are the two ways an invitation makes an account. during runs with
// the invitation used and nothing stored yet.
var inviteUses = map[string]func(ctx context.Context, s *Store, at time.Time, during func()) error{
	"link": func(ctx context.Context, s *Store, at time.Time, during func()) error {
		return s.Access().InTx(ctx, func(r access.Repo) error {
			if err := r.CreateAccount(ctx, &account.Account{ID: invited, Role: account.RoleMember, CreatedAt: at}); err != nil {
				return err
			}
			if err := r.UseInviteLink(ctx, "link", invited, at); err != nil {
				return err
			}
			during()
			return nil
		})
	},
	"email": func(ctx context.Context, s *Store, at time.Time, during func()) error {
		return s.Account().InTx(ctx, func(r account.Repo) error {
			if err := r.CreateAccount(ctx, &account.Account{ID: invited, Email: "new@x.dev", Role: account.RoleMember, CreatedAt: at}); err != nil {
				return err
			}
			ok, err := r.AcceptInvite(ctx, "iv_1", invited, at)
			if err == nil && !ok {
				err = kernel.NotFound("ended")
			}
			if err == nil {
				during()
			}
			return err
		})
	},
}

func openInviting(t *testing.T, at time.Time) *Store {
	t.Helper()
	s := openEmpty(t)
	r, ctx := s.Account(), t.Context()
	must(t, r.CreateAccount(ctx, &account.Account{ID: sender, Email: "mai@x.dev", Role: account.RoleAdmin, CreatedAt: at}))
	must(t, r.CreateInviteLink(ctx, account.InviteLink{ID: "il_1", InvitedBy: string(sender), People: 5, ExpiresAt: at.Add(time.Hour).UnixMilli()}, "link", at))
	must(t, r.CreateInvite(ctx, &account.Invite{ID: "iv_1", TokenHash: "mail", Email: "new@x.dev", Role: account.RoleMember, InvitedBy: sender,
		CreatedAt: at, ExpiresAt: at.Add(time.Hour)}))
	return s
}

// waitsOrEnds returns once a transaction waits for another's lock, true, or
// done has its answer, false.
func waitsOrEnds(ctx context.Context, t *testing.T, s *Store, done chan error) bool {
	t.Helper()
	return alsoWaitsOrEnds(ctx, t, s, 0, done)
}

// alsoWaitsOrEnds is waitsOrEnds beside others that wait already.
func alsoWaitsOrEnds(ctx context.Context, t *testing.T, s *Store, others int, done chan error) bool {
	t.Helper()
	for range 2000 {
		var n int
		must(t, s.p.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n))
		if n > others {
			return true
		}
		select {
		case err := <-done:
			done <- err
			return false
		case <-time.After(5 * time.Millisecond):
		}
	}
	t.Fatal("neither waits nor ends")
	return false
}

// Of using an invitation and suspending its sender in the same moment, the
// second sees what the first did: no account is made after the suspension.
func TestUsingAnInvitationWaitsForItsSendersSuspension(t *testing.T) {
	at := time.UnixMilli(1_800_000_000_000)
	for name, use := range inviteUses {
		t.Run(name+", suspended first", func(t *testing.T) {
			s, ctx := openInviting(t, at), t.Context()
			used := make(chan error, 1)
			must(t, s.Account().InTx(ctx, func(r account.Repo) error {
				if _, err := r.SetSuspended(ctx, sender, &at); err != nil {
					return err
				}
				go func() { used <- use(ctx, s, at, func() {}) }()
				if !waitsOrEnds(ctx, t, s, used) {
					t.Error("the invitation was used without waiting for the suspension")
				}
				return nil
			}))
			if err := <-used; !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("used after the suspension: %v", err)
			}
			if _, err := s.Account().GetAccount(ctx, invited); !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("the account is there: %v", err)
			}
		})
		t.Run(name+", used first", func(t *testing.T) {
			s, ctx := openInviting(t, at), t.Context()
			suspended := make(chan error, 1)
			must(t, use(ctx, s, at, func() {
				go func() {
					_, err := s.Account().SetSuspended(ctx, sender, &at)
					suspended <- err
				}()
				if !waitsOrEnds(ctx, t, s, suspended) {
					t.Error("suspended while the invitation was being used")
				}
			}))
			must(t, <-suspended)
			_, err := s.Account().GetAccount(ctx, invited)
			must(t, err)
		})
	}
}

// Using an invitation while its sender's account is being deleted ends well
// for both.
func TestUsingAnInvitationDuringItsSendersDeletion(t *testing.T) {
	at := time.UnixMilli(1_800_000_000_000)
	for name, use := range inviteUses {
		t.Run(name, func(t *testing.T) {
			s, ctx := openInviting(t, at), t.Context()
			// The deletion stops where it ends the address's sign-ins.
			hold, done, err := s.p.Begin(ctx)
			must(t, err)
			defer done()
			_, err = hold.ExecContext(ctx, "LOCK TABLE email_codes IN SHARE MODE")
			must(t, err)
			deleted, used := make(chan error, 1), make(chan error, 1)
			go func() {
				_, err := s.Archive().DeleteAccount(ctx, account.Deletion{Owner: sender, Email: "mai@x.dev", Role: account.RoleAdmin, Actor: sender,
					Log: account.Action{ID: kernel.NewID("al"), At: at}})
				deleted <- err
			}()
			if !waitsOrEnds(ctx, t, s, deleted) {
				t.Fatalf("the deletion didn't wait: %v", <-deleted)
			}
			go func() { used <- use(ctx, s, at, func() {}) }()
			select {
			case err := <-used:
				must(t, err)
			case <-time.After(5 * time.Second):
				t.Error("the invitation waits for the deletion")
				must(t, hold.Rollback())
				t.Fatalf("used: %v, deleted: %v", <-used, <-deleted)
			}
			must(t, hold.Rollback())
			must(t, <-deleted)
		})
	}
}
