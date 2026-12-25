package storetest

import "testing"

// testKeepSharp: pictures are made smaller until the owner says otherwise,
// the last choice wins, and one account's choice is not another's.
func testKeepSharp(t *testing.T, s Store) {
	r := s.Files()
	if sharp, err := r.KeepSharp(ctx, owner); err != nil || sharp {
		t.Fatalf("never set: %v %v", sharp, err)
	}
	for _, want := range []bool{true, false, true} {
		must(t, r.SetKeepSharp(ctx, owner, want, t0))
		if sharp, err := r.KeepSharp(ctx, owner); err != nil || sharp != want {
			t.Fatalf("set %v: %v %v", want, sharp, err)
		}
	}
	if sharp, err := r.KeepSharp(ctx, "o_someone_else"); err != nil || sharp {
		t.Fatalf("another account: %v %v", sharp, err)
	}
}
