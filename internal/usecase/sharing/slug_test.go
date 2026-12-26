package sharing

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type slugStore struct {
	Store
	lookups int
}

func (s *slugStore) GetCopyBySlug(context.Context, string) (*Copy, error) {
	s.lookups++
	return nil, noSuchPage()
}

type publicAccounts struct{ Accounts }

func (publicAccounts) Public() bool { return true }

func TestInvalidPageNamesNeverReachTheStore(t *testing.T) {
	store := &slugStore{}
	s := &Service{d: Deps{Store: store, Accounts: publicAccounts{}}}
	ctx := t.Context()
	for _, slug := range []string{"a\x00", "\xff"} {
		_, public := s.PublicCopy(ctx, slug)
		person := s.CheckPersonLink(ctx, slug)
		_, report := s.copyAt(ctx, "/p/"+slug)
		if s.HiddenPublic(ctx, slug, "id") || !kernel.Is(public, kernel.KindNotFound) || !kernel.Is(person, kernel.KindNotFound) || !kernel.Is(report, kernel.KindNotFound) {
			t.Errorf("%q should name no page", slug)
		}
	}
	if store.lookups != 0 {
		t.Errorf("got %d lookups for invalid page names", store.lookups)
	}
}
