package storetest

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func testSharingLimits(t *testing.T, s Store) {
	st := s.Sharing()
	must(t, st.InTx(ctx, func(r sharing.Repo) error {
		addHost := func(id string) error {
			return r.CreateShareHost(ctx, &sharingdomain.Host{Owner: "one", ID: id, Name: id, URL: "https://" + id + ".example", CreatedAt: at})
		}
		addKey := func(id string) error {
			return r.CreateHostKey(ctx, &sharingdomain.HostKey{Owner: "one", ID: id, Label: id, KeyHash: id, CreatedAt: at})
		}
		for i := range 100 {
			id := fmt.Sprintf("item%d", i)
			if err := addHost(id); err != nil {
				return err
			}
			if err := addKey(id); err != nil {
				return err
			}
		}
		for name, add := range map[string]func(string) error{"host": addHost, "key": addKey} {
			if err := add("extra"); !kernel.Is(err, kernel.KindConflict) {
				t.Errorf("101st %s: %v", name, err)
			}
		}
		if err := r.DeleteShareHost(ctx, "one", "item0"); err != nil {
			return err
		}
		if err := r.DeleteHostKey(ctx, "one", "item0"); err != nil {
			return err
		}
		if err := addHost("replacement"); err != nil {
			return err
		}
		return addKey("replacement")
	}))
	hosts, err := st.ListShareHosts(ctx, "one")
	must(t, err)
	keys, err := st.ListHostKeys(ctx, "one")
	must(t, err)
	if len(hosts) != 100 || len(keys) != 100 {
		t.Errorf("got %d hosts, %d keys", len(hosts), len(keys))
	}
}
