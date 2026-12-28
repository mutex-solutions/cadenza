package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// testKeysWithoutAccount: machines, removed ones too, and host keys go when
// their account doesn't exist; a suspended account keeps its own.
func testKeysWithoutAccount(t *testing.T, s Store) {
	suspended := t0
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: "o_here", Email: "ana@example.com", Role: account.RoleMember, CreatedAt: t0}))
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: "o_paused", Email: "bao@example.com", Role: account.RoleMember, CreatedAt: t0, SuspendedAt: &suspended}))
	hash := map[string]string{} // of each machine's key and each host key, by whose it is
	add := func(owner kernel.OwnerID, name string) {
		t.Helper()
		m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: owner, Name: name, KeyHash: kernel.NewID("h"), CreatedAt: t0, LastSeenAt: t0}
		if name == "removed" {
			m.RemovedAt = &suspended
		}
		must(t, s.Access().CreateMachine(ctx, m))
		k := &sharingdomain.HostKey{ID: kernel.NewID("hk"), Owner: owner, Label: name, KeyHash: kernel.NewID("h"), CreatedAt: t0, LastUsedAt: t0}
		must(t, s.Sharing().CreateHostKey(ctx, k))
		hash[string(owner)+" "+name] = m.KeyHash
	}
	add("o_here", "vm")
	add("o_paused", "vm")
	add("o_gone", "vm")
	add("o_gone", "removed")
	for _, want := range []int{2, 0} { // the second start finds nothing
		if m, k, err := s.Access().DeleteKeysWithoutAccount(ctx); err != nil || m != want || k != want {
			t.Fatalf("deleted %d machines and %d host keys, %v; want %d of each", m, k, err, want)
		}
	}
	for whose, h := range hash {
		_, err := s.Access().GetMachineByKeyHash(ctx, h)
		if gone := whose == "o_gone vm" || whose == "o_gone removed"; gone != kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("the machine of %s: %v", whose, err)
		}
	}
	for owner, want := range map[kernel.OwnerID]int{"o_here": 1, "o_paused": 1, "o_gone": 0} {
		if keys, err := s.Sharing().ListHostKeys(ctx, owner); err != nil || len(keys) != want {
			t.Errorf("%s has %d host keys, %v; want %d", owner, len(keys), err, want)
		}
	}
}
