package catalog_test

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestRemovingANameMakesRoomForAnother(t *testing.T) {
	s := newService(t)
	add := func(name string) error { _, err := s.Make(ctx, "o_1", "agent", block(name, 1)); return err }
	for i := range 200 {
		if err := add(fmt.Sprintf("card-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := add("one-more"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a name past 200: %v", err)
	}
	if err := s.Change(ctx, "o_1", "block", "card-7", "delete", 0); err != nil {
		t.Fatal(err)
	}
	if err := add("one-more"); err != nil {
		t.Errorf("after removing one: %v", err)
	}
	if err := add("two-more"); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("removing one made room for two: %v", err)
	}
}

// A removed name that comes back takes a place as a new one does, whether its
// removal is undone or a version added since is chosen.
func TestARemovedNameNeedsRoomToComeBack(t *testing.T) {
	s := newService(t)
	add := func(name string, n int) error { _, err := s.Make(ctx, "o_1", "agent", block(name, n)); return err }
	change := func(name, action string, version int) error {
		return s.Change(ctx, "o_1", "block", name, action, version)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := range 200 {
		must(add(fmt.Sprintf("card-%d", i), 1))
	}
	full := add("one-more", 1)
	must(change("card-7", "restore", 0)) // not removed: nothing to make room for
	must(change("card-7", "delete", 0))
	must(add("one-more", 1))
	must(add("card-7", 2)) // waits until the owner chooses it
	for action, version := range map[string]int{"restore": 0, "use": 2} {
		err := change("card-7", action, version)
		if !kernel.Is(err, kernel.KindInvalid) || err.Error() != full.Error() {
			t.Errorf("%s with 200 names in use: %v, want %v", action, err, full)
		}
	}
	must(change("one-more", "delete", 0))
	must(change("card-7", "restore", 0))
}

// An agent's proposals fill up what agents may add, not what the owner may.
func TestProposalsLeaveTheOwnerRoomForVersions(t *testing.T) {
	s := newService(t)
	add := func(source string, n int) error { _, err := s.Make(ctx, "o_1", source, block("card", n)); return err }
	n := 0
	for ; n < 50; n++ {
		if err := add("agent", n); err != nil {
			t.Fatal(err)
		}
	}
	if err := add("agent", n); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an agent's version past 50: %v", err)
	}
	if check := s.CheckPaste(ctx, "o_1", string(block("card", n)), "", nil); len(check.Problems) > 0 {
		t.Errorf("the owner's check: %v", check.Problems)
	}
	for ; n < 99; n++ {
		if err := add("owner", n); err != nil {
			t.Fatalf("the owner's version %d: %v", n+1, err)
		}
	}
	if err := add("owner", n); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("the owner's version past 50 of their own: %v", err)
	}
}

// Removed names stay stored for the pages made with them, so with them an
// account has a limit as well.
func TestRemovedNamesHaveALimitOfTheirOwn(t *testing.T) {
	repo := testRepo(t)
	s := newServiceOver(repo)
	add := func(name string, n int) error { _, err := s.Make(ctx, "o_1", "agent", block(name, n)); return err }
	if err := add("kept", 1); err != nil {
		t.Fatal(err)
	}
	err := repo.Change(ctx, "o_1", func(w catalogdomain.Writer) error {
		for i := range 999 {
			if err := w.PutHead(ctx, "o_1", catalogdomain.Head{Kind: "block", Name: fmt.Sprintf("gone-%d", i), Use: 1, Deleted: 1, Created: 1}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := add("one-more", 1); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("a name past 1,000 with the removed ones: %v", err)
	}
	if err := add("kept", 2); err != nil {
		t.Errorf("a version of a name the account has: %v", err)
	}
}
