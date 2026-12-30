package storetest

import (
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func lastWriteTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){"LastWrite": testLastWrite}
}

// The store knows when a write last got through, with and without a
// transaction; a read and a write that was taken back don't count.
func testLastWrite(t *testing.T, s Store) {
	last := s.LastWrite()
	same := func(what string) {
		t.Helper()
		if got := s.LastWrite(); !got.Equal(last) {
			t.Fatalf("%s counted as a write: %v, then %v", what, last, got)
		}
	}
	later := func(what string) {
		t.Helper()
		got := s.LastWrite()
		if !got.After(last) {
			t.Fatalf("%s didn't count: %v, then %v", what, last, got)
		}
		last = got
	}
	must(t, s.Settings().SetSetting(ctx, "vapid", "a"))
	later("a write of its own")
	e := eventlogdomain.Event{Owner: "o", Kind: "k"}
	must(t, s.Access().AppendEvent(ctx, &e))
	later("a write returning one row")
	_, err := s.Access().AppendEventForAll(ctx, e, e)
	must(t, err)
	later("a write returning a list")
	must(t, s.Access().InTx(ctx, func(access.Repo) error { return nil }))
	later("a transaction")
	if _, err := s.Settings().GetSetting(ctx, "vapid"); err != nil {
		t.Fatal(err)
	}
	same("a read")
	refused := errors.New("refused")
	if err := s.Access().InTx(ctx, func(r access.Repo) error {
		if err := r.AppendEvent(ctx, &e); err != nil {
			return err
		}
		return refused
	}); !errors.Is(err, refused) {
		t.Fatal(err)
	}
	same("a transaction taken back")
}
