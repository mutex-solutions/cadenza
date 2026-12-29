// Sharing exports show only copies the recipient can see, without the content or the sender's private fields.

package storetest

import (
	"reflect"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func testArchiveSharing(t *testing.T, s Store) {
	st := s.Sharing()
	for _, id := range []kernel.OwnerID{"sender", "suspended"} {
		must(t, s.Account().CreateAccount(ctx, &account.Account{ID: id, Role: account.RoleMember, CreatedAt: at}))
	}
	_, err := s.Account().SetSuspended(ctx, "suspended", &at)
	must(t, err)
	must(t, st.SaveProfile(ctx, sharingdomain.Profile{Owner: "sender", Handle: "someone", Email: "private@example.com"}))
	must(t, st.AddContact(ctx, "sender", "other", at))
	must(t, st.AddBlock(ctx, "sender", "blocked", at))
	add := func(from, to kernel.OwnerID, state string, removed bool) string {
		c, err := sharing.NewCopy(from, sharingdomain.AudiencePerson, sharing.CopyContent{Title: "Private", Kind: "post", Version: 1}, sharing.CopyOrigin{}, at)
		must(t, err)
		must(t, st.CreateCopy(ctx, c))
		must(t, st.CreateRecipient(ctx, &sharingdomain.Recipient{CopyID: c.ID, Person: to, State: state, CreatedAt: at, UpdatedAt: at}))
		if removed {
			must(t, st.RemoveCopy(ctx, c.ID, at))
		}
		return c.ID
	}
	request := add("sender", owner, sharingdomain.ShareRequest, false)
	accepted := add("sender", owner, sharingdomain.ShareAccepted, false)
	add("sender", owner, sharingdomain.ShareBlocked, false)
	add("sender", owner, sharingdomain.ShareDeclined, false)
	add("sender", owner, sharingdomain.ShareAccepted, true)
	add("sender", "other", sharingdomain.ShareAccepted, false)
	add("suspended", owner, sharingdomain.ShareRequest, false)
	got := map[string]account.Row{}
	must(t, s.Archive().Export(ctx, owner, func(string, account.Row) error { return nil }, func(r account.Row) error {
		id, _ := r["id"].(string)
		got[id] = r
		return nil
	}))
	want := map[string]account.Row{
		request:  {"kind": "received", "id": request, "from_id": "sender", "state": sharingdomain.ShareRequest},
		accepted: {"kind": "received", "id": accepted, "from_id": "sender", "state": sharingdomain.ShareAccepted},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("received references: got %v, want %v", got, want)
	}
}

// An export names people as the lists do: somebody who blocked the owner has the
// handle and the name from then, whatever they changed since.
func testArchiveSharingBlockers(t *testing.T, s Store) {
	st := s.Sharing()
	for who, blocks := range map[kernel.OwnerID]bool{"moved": true, "stayed": true, "friend": false} {
		p := handled(who, string(who)+".old")
		p.Name = "Old"
		must(t, st.SaveProfile(ctx, p))
		if blocks {
			must(t, st.AddBlock(ctx, who, owner, at))
		}
		if who != "stayed" {
			p.Handle, p.Name, p.ChangedAt = string(who)+".now", "Now", at.Add(time.Hour)
			must(t, st.AddOldHandle(ctx, sharingdomain.NewOldHandle(who, string(who)+".old", sharingdomain.HandleChanged, p.ChangedAt)))
			must(t, st.SaveProfile(ctx, p))
		}
		must(t, st.AddContact(ctx, owner, who, at))
		must(t, st.AddBlock(ctx, owner, who, at))
	}
	check := func(when string) {
		t.Helper()
		got := map[string]any{}
		must(t, s.Archive().Export(ctx, owner, func(string, account.Row) error { return nil }, func(r account.Row) error {
			if kind, _ := r["kind"].(string); kind == "contact" || kind == "block" {
				person, _ := r["person_id"].(string)
				got[kind+" "+person] = [2]any{r["handle"], r["name"]}
			}
			return nil
		}))
		want := map[string]any{}
		for _, kind := range []string{"contact ", "block "} {
			want[kind+"moved"], want[kind+"stayed"], want[kind+"friend"] = [2]any{"moved.old", "Old"}, [2]any{"stayed.old", "Old"}, [2]any{"friend.now", "Now"}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", when, got, want)
		}
	}
	check("after the change")
	must(t, st.PurgeOldHandles(ctx, at.Add(3*sharingdomain.UsedBeforeFor)))
	check("once the old handle is forgotten")
}
