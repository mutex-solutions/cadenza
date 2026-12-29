package access

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// oneRowStore keeps the sign-in settings; afterRead runs once, between the
// first read and whatever is saved from it.
type oneRowStore struct {
	Store
	row       atomic.Pointer[[]byte]
	afterRead func()
}

func (s *oneRowStore) InTx(_ context.Context, fn func(Repo) error) error { return fn(s) }

func (s *oneRowStore) SigninSettings(context.Context) ([]byte, error) {
	row := s.row.Load()
	if f := s.afterRead; f != nil {
		s.afterRead = nil
		f()
	}
	if row == nil {
		return nil, kernel.NotFound("no settings")
	}
	return *row, nil
}

func (s *oneRowStore) SaveSigninSettings(_ context.Context, v []byte, _ time.Time) error {
	s.row.Store(&v)
	return nil
}

func (s *oneRowStore) AppendSecurity(context.Context, *SecurityEntry) error { return nil }

func (s *oneRowStore) Account(_ context.Context, id kernel.OwnerID) (*Account, error) {
	return &Account{ID: id, Role: AccountOwner}, nil
}

func (s *oneRowStore) GetOwner(context.Context) (*accessdomain.Owner, error) {
	return nil, kernel.NotFound("no owner")
}

// Another admin's change that arrives between reading and saving waits its
// turn; without that, it would be saved and then undone.
func TestTwoAdminsChangingSettingsAtOnceBothCount(t *testing.T) {
	st := &oneRowStore{}
	s := NewSignin(SigninDeps{Store: st, Clock: kernel.NewFakeClock(time.Unix(0, 0))})
	admin := &accessdomain.Principal{Owner: "o_1", Role: accessdomain.RoleOwner}
	on, off, other := true, false, make(chan error, 1)
	st.afterRead = func() {
		change := func() {
			_, err := s.ChangeSettings(t.Context(), admin, SigninSettingsChange{EmailLink: &off})
			other <- err
		}
		if s.settingsMu.TryLock() { // nobody has the turn: the other change slips in
			s.settingsMu.Unlock()
			change()
			return
		}
		go change()
	}
	if _, err := s.ChangeSettings(t.Context(), admin, SigninSettingsChange{Password: &on}); err != nil {
		t.Fatal(err)
	}
	if err := <-other; err != nil {
		t.Fatal(err)
	}
	got, err := s.Settings(t.Context())
	if err != nil || !got.Passkey || got.EmailLink || !got.Password {
		t.Fatalf("settings = %+v, %v", got, err)
	}
}
