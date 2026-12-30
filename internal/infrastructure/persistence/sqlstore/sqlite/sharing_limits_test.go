package sqlite

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestOlderSharingListsRemainRemovable(t *testing.T) {
	ctx, s := t.Context(), openMemory(t)
	const rows = `WITH RECURSIVE items(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM items WHERE n<101) `
	for _, q := range []string{
		`INSERT INTO share_hosts(id,owner_id,name,url,host_key,agents_may_publish,publishes,created_at) SELECT n,'one','host','https://example.org','',0,0,n FROM items`,
		`INSERT INTO host_keys(id,owner_id,label,key_hash,created_at,last_used_at) SELECT n,'one','label',n,n,0 FROM items`,
	} {
		if _, err := s.p.ExecContext(ctx, rows+q); err != nil {
			t.Fatal(err)
		}
	}
	st := s.Sharing()
	hosts, err := st.ListShareHosts(ctx, "one")
	if err != nil || len(hosts) != 101 || hosts[100].ID != "101" {
		t.Fatalf("hosts: %d, %v", len(hosts), err)
	}
	keys, err := st.ListHostKeys(ctx, "one")
	if err != nil || len(keys) != 101 || keys[100].ID != "101" {
		t.Fatalf("keys: %d, %v", len(keys), err)
	}
	if err := st.CreateShareHost(ctx, &sharingdomain.Host{Owner: "one", ID: "extra"}); !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("new host: %v", err)
	}
	if err := st.CreateHostKey(ctx, &sharingdomain.HostKey{Owner: "one", ID: "extra"}); !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("new key: %v", err)
	}
	if err := st.DeleteShareHost(ctx, "one", "101"); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteHostKey(ctx, "one", "101"); err != nil {
		t.Fatal(err)
	}
}
