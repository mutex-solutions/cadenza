package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A host key is shown once, found by its secret alone, and stops working
// when removed (T11).
func TestHostKeys(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AddHostKey(ctx, f.ana, "Home")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, out.Key)
	must(t, err)
	if k.Owner != f.ana || k.ID != out.ID {
		t.Fatalf("key %+v", k)
	}
	list, err := f.Sharing.HostKeys(ctx, f.ana)
	must(t, err)
	if len(list.Keys) != 1 || list.Keys[0].Label != "Home" || list.Keys[0].LastUsedAt == 0 {
		t.Fatalf("keys %+v", list)
	}
	must(t, f.Sharing.RemoveHostKey(ctx, f.ana, out.ID))
	_, err = f.Sharing.AuthenticateHostKey(ctx, out.Key)
	wantKind(t, err, kernel.KindUnauthorized, "a removed key")
}
