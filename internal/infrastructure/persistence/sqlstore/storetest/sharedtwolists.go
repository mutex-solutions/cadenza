package storetest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// testSharedTwoLists: Shared with you reads copies and pages together, a part
// at a time. However many newer rows of one list are taken down, the older ones
// of the other are listed, up to the most rows it lists at all.
func testSharedTwoLists(newer, older func(t *testing.T, s Store, id string, at time.Time)) func(*testing.T, Store) {
	return func(t *testing.T, s Store) {
		const most = 1000 // rows it reads at a time, and lists
		withAccounts(t, s)
		people := fakePeople{email: map[kernel.OwnerID]string{owner: "owner@example.com"}}
		svc := sharing.NewService(sharing.Deps{Store: s.Sharing(), Artifacts: planOnly{}, Remote: &sourceBefore{}, Accounts: people, Clock: fixedClock{},
			Publisher: eventlog.NewBus(0), BaseURL: "https://here.test"})
		old := []string{"c_3", "c_2", "c_1"}
		for i, id := range old {
			older(t, s, id, t0.Add(-time.Duration(i)*time.Minute))
		}
		for i := range most + 5 {
			newer(t, s, fmt.Sprintf("c_new%04d", i), t0.Add(time.Duration(i/7+1)*time.Second)) // seven at a time tie
		}
		// listed are the ids while the newer rows from this one on are down.
		listed := func(from int) (ids []string) {
			t.Helper()
			svc.UseTakedowns(func(link string) bool {
				_, n, found := strings.Cut(link, "slug-c_new")
				return found && n >= fmt.Sprintf("%04d", from)
			})
			list, err := svc.SharedWithPages(ctx, owner, "")
			must(t, err)
			for i := range list.Items {
				ids = append(ids, list.Items[i].ID)
			}
			return ids
		}
		if got := listed(0); !slices.Equal(got, old) {
			t.Errorf("with every newer one down: %d rows, want %v", len(got), old)
		}
		if got := listed(most - 3); len(got) != most || !slices.Equal(got[most-3:], old) {
			t.Errorf("with %d newer ones: %d rows, want %d that end with %v", most-3, len(got), most, old)
		}
	}
}

func receivedCopy(t *testing.T, s Store, id string, at time.Time) {
	t.Helper()
	addSharedCopy(t, s, sharedCopySpec{id: id, title: "Copy", delivery: sharingdomain.Accept, at: t0, receivedAt: at})
}

func receivedPage(t *testing.T, s Store, id string, at time.Time) {
	t.Helper()
	addPage(t, s, id, sharingdomain.ShareAccepted, at)
}
