package sharing_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Saving settings returns the same recipient list as opening People.
type countedPeople struct {
	sharing.Store
	reads int
	batch []kernel.OwnerID
}

func (r *countedPeople) GetProfile(c context.Context, id kernel.OwnerID) (sharingdomain.Profile, error) {
	r.reads++
	return r.Store.GetProfile(c, id)
}

func (r *countedPeople) Profiles(c context.Context, ids []kernel.OwnerID) (map[kernel.OwnerID]sharingdomain.Profile, error) {
	r.reads++
	r.batch = slices.Clone(ids)
	return r.Store.Profiles(c, ids)
}

func TestPeopleBatchesRecipientsOutsideContacts(t *testing.T) {
	f := setup(t)
	store := &countedPeople{Store: f.Store.Sharing()}
	svc := sharing.NewService(sharing.Deps{Store: store, Accounts: f.Accounts, Clock: f.Clock, BaseURL: f.BaseURL})
	for i, handle := range []string{"bao", "chi"} {
		f.sendOf(t, f.publish(t, ""), handle)
		store.reads = 0
		p, err := svc.People(ctx, f.ana)
		must(t, err)
		if len(p.SentTo) != i+1 {
			t.Fatalf("got %d recipients, want %d", len(p.SentTo), i+1)
		}
		if store.reads > 2 {
			t.Fatalf("%d profile reads for %d recipients; want at most one owner and one batch", store.reads, i+1)
		}
	}
}

func TestSetPeopleBatchesEachRecipientOnce(t *testing.T) {
	f := setup(t)
	for _, to := range []string{"@bao", "@chi", "@bao"} {
		f.Clock.Advance(time.Second)
		f.sendOf(t, f.publish(t, ""), to)
	}
	store := &countedPeople{Store: f.Store.Sharing()}
	name := "Ana"
	got, err := testService(f, store, nil).SetPeople(ctx, f.ana, sharing.PeopleInput{Name: &name})
	must(t, err)
	if len(got.SentTo) != 2 || got.SentTo[0].Handle != "bao" || got.SentTo[1].Handle != "chi" {
		t.Fatalf("sent to %+v, want bao then chi", got.SentTo)
	}
	if store.reads > 2 || !slices.Equal(store.batch, []kernel.OwnerID{f.bao, f.chi}) {
		t.Errorf("%d profile reads, batch %v; want one owner and one batch of two recipients", store.reads, store.batch)
	}
}
