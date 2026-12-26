package sharing

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A sender with no handle and no name (from before handles) gets a name
// that says where they are, never their email address.
func TestPersonViewFallsBackToTheServer(t *testing.T) {
	p := personView(sharingdomain.Profile{Owner: "o_1", Email: "ana@acme.dev"}, "cadenza.test", nil)
	if p.Name != "Someone on cadenza.test" || p.Handle != "" {
		t.Fatalf("no handle or name: %+v", p)
	}
	if p := personView(sharingdomain.Profile{Owner: "o_1", Handle: "ana"}, "cadenza.test", nil); p.Name != "" {
		t.Fatalf("a handle alone: %+v", p)
	}
}

type listProfiles struct {
	Repo
	requested []kernel.OwnerID
}

func (r *listProfiles) Profiles(_ context.Context, ids []kernel.OwnerID) (map[kernel.OwnerID]sharingdomain.Profile, error) {
	r.requested = append(r.requested, ids...)
	return map[kernel.OwnerID]sharingdomain.Profile{"sender": {Owner: "sender", Handle: "ma1", Name: "Mai"}}, nil
}

// A hundred rows from the same person need one look-alike check per list.
func TestRepeatedSenderReusesTheViewersPerson(t *testing.T) {
	ctx := t.Context()
	store := &listProfiles{}
	v := viewer{contacts: []sharingdomain.Profile{{Owner: "contact", Handle: "mai"}}}
	if err := v.load(ctx, store, []kernel.OwnerID{"sender"}); err != nil {
		t.Fatal(err)
	}
	var who Person
	var err error
	allocs := testing.AllocsPerRun(100, func() { who, err = v.lookup(ctx, store, "sender") })
	if err != nil || who.LooksLike != "mai" {
		t.Fatalf("sender: %+v, %v", who, err)
	}
	if allocs != 0 {
		t.Errorf("%g allocations per repeated sender in one list", allocs)
	}
}

func TestListLoadsOnlySendersNotInContacts(t *testing.T) {
	ctx := t.Context()
	store := &listProfiles{}
	v := viewer{contacts: []sharingdomain.Profile{{Owner: "contact", Handle: "mai"}}}
	for _, ids := range [][]kernel.OwnerID{{"contact", "contact"}, {"sender", "contact"}, {"sender"}} {
		if err := v.load(ctx, store, ids); err != nil {
			t.Fatal(err)
		}
	}
	if len(store.requested) != 1 || store.requested[0] != "sender" {
		t.Fatalf("read %v, want only the sender outside Contacts once", store.requested)
	}
	who, err := v.lookup(ctx, store, "contact")
	if err != nil || who.Handle != "mai" {
		t.Errorf("lost the contact: %+v, %v", who, err)
	}
}
