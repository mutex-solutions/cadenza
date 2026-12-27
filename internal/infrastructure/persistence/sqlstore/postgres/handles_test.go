package postgres

// Handles that change while something else reads them: it takes an engine with
// more than one writer.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

var handlesAt = time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)

// zane is a database with one member, live as @zane.
func zane(t *testing.T) *Store {
	t.Helper()
	s := openEmpty(t)
	must(t, s.Account().CreateAccount(t.Context(), &account.Account{ID: "o_z", Role: account.RoleMember, Email: "z@example.com", CreatedAt: handlesAt}))
	p := sharingdomain.DefaultProfile("o_z")
	p.GoLive("zane", handlesAt)
	must(t, s.Sharing().SaveProfile(t.Context(), p))
	return s
}

type nobodyHere struct{ sharing.Accounts }

func (nobodyHere) Limits(kernel.OwnerID) kernel.AccountLimits { return kernel.DefaultLimits(false) }
func (nobodyHere) Public() bool                               { return true }
func (nobodyHere) Suspended(kernel.OwnerID) bool              { return false }
func (nobodyHere) ByEmail(context.Context, string) (*account.Account, error) {
	return nil, kernel.NotFound("not found")
}
func (nobodyHere) InvitesStopped(context.Context, string) (bool, error) { return false, nil }

type noFiles struct{ sharing.Files }

func (noFiles) ConfirmCopy(context.Context, kernel.OwnerID, []media.FileRef) (files.CopyReader, error) {
	return nil, nil
}

type lastMail struct{ subject string }

func (m *lastMail) Enabled() bool { return true }

func (m *lastMail) Send(_ context.Context, msg account.Mail) error {
	m.subject = msg.Subject
	return nil
}

// afterProfile runs then once a transaction read a profile.
type afterProfile struct {
	sharing.Store
	then func() error
}

func (s *afterProfile) InTx(ctx context.Context, fn func(sharing.Repo) error) error {
	return s.Store.InTx(ctx, func(r sharing.Repo) error { return fn(afterProfileRepo{r, s}) })
}

type afterProfileRepo struct {
	sharing.Repo
	s *afterProfile
}

func (r afterProfileRepo) GetProfile(ctx context.Context, id kernel.OwnerID) (sharingdomain.Profile, error) {
	p, err := r.Repo.GetProfile(ctx, id)
	if then := r.s.then; err == nil && then != nil {
		r.s.then = nil
		err = then()
	}
	return p, err
}

// The sender changes their handle between the check of the one shown and the
// invite: the email names the one shown.
func TestAnInviteNamesTheHandleShown(t *testing.T) {
	s, mail := zane(t), &lastMail{}
	d := sharing.Deps{Store: s.Sharing(), Clock: kernel.NewFakeClock(handlesAt), Publisher: eventlog.NewBus(0), Accounts: nobodyHere{},
		Files: noFiles{}, Mailer: mail, BaseURL: "https://team.test"}
	other := sharing.NewService(d)
	between := &afterProfile{Store: s.Sharing(), then: func() error {
		h := "zoe"
		_, err := other.SetPeople(t.Context(), "o_z", sharing.PeopleInput{Handle: &h})
		return err
	}}
	d.Store = between
	svc := sharing.NewService(d)
	_, err := svc.Receive(t.Context(), &sharingdomain.HostKey{ID: "hk_z", Owner: "o_z"}, sharing.IncomingCopy{
		Audience: sharingdomain.AudiencePerson, To: "new@example.com", As: "zane", Content: sharing.CopyContent{Title: "Plan", Kind: "note", Version: 1}})
	must(t, err)
	svc.FinishMail()
	if between.then != nil || !strings.HasPrefix(mail.subject, "@zane ") {
		t.Fatalf("shown @zane, changed %v, mailed %q", between.then == nil, mail.subject)
	}
}

// An account is deleted while its handle changes: the last one is held.
func TestADeletionHoldsTheLastHandle(t *testing.T) {
	s := zane(t)
	deleted := make(chan error, 1)
	must(t, s.Sharing().InTx(t.Context(), func(r sharing.Repo) error {
		if err := r.LockHandles(t.Context()); err != nil {
			return err
		}
		p, err := r.GetProfile(t.Context(), "o_z")
		if err != nil {
			return err
		}
		p.GoLive("zoe", handlesAt)
		if err := r.SaveProfile(t.Context(), p); err != nil {
			return err
		}
		go func() {
			_, err := s.Archive().DeleteAccount(t.Context(), account.Deletion{Owner: "o_z", Actor: "o_z", Email: "z@example.com", Role: account.RoleMember,
				Log: account.Action{ID: "al_z", At: handlesAt}})
			deleted <- err
		}()
		waitForLockWait(t.Context(), t, s)
		return nil
	}))
	must(t, <-deleted)
	old, err := s.Sharing().OldHandlesLike(t.Context(), "zoe")
	must(t, err)
	if len(old) != 1 || !old[0].Held(handlesAt) {
		t.Fatalf("@zoe after the deletion: %+v", old)
	}
}
