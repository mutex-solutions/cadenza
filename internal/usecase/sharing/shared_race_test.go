package sharing_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// betweenStore runs between once, when the contacts are read: after
// SharedCopy read the copy and before it records the opening.
type betweenStore struct {
	sharing.Store
	between func()
}

func (b *betweenStore) ListContacts(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Profile, error) {
	if f := b.between; f != nil {
		b.between = nil
		f()
	}
	return b.Store.ListContacts(ctx, owner)
}

// Always accept that lands while a copy is being opened stays: the sender
// sees the copy as opened, not as pending for good.
func TestOpeningKeepsAnAlwaysAcceptThatLandedMeanwhile(t *testing.T) {
	f := setup(t)
	id := f.sharedFor(t, f.bao)
	_, err := f.Sharing.Decide(ctx, f.bao, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	store := &betweenStore{Store: f.Store.Sharing(), between: func() { must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true)) }}
	svc := sharing.NewService(sharing.Deps{Store: store, Artifacts: f.Library, Files: f.Files, Renderer: testkit.Markdown{},
		Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL})
	_, err = svc.SharedCopy(ctx, f.bao, id)
	must(t, err)
	rc, err := f.Store.Sharing().GetRecipient(ctx, id, f.bao)
	must(t, err)
	if !rc.Delivered || rc.OpenedAt.IsZero() {
		t.Fatalf("the sender sees delivered %v, opened %v; want both", rc.Delivered, !rc.OpenedAt.IsZero())
	}
}
