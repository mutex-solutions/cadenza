package infrastructure

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase"
)

func TestServerIDIsMadeOnceAndIsAnotherOnANewDatabase(t *testing.T) {
	ctx := context.Background()
	open := func() *sqlite.Store {
		st, err := sqlite.OpenWrapped(ctx, ":memory:", migrated.Driver, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		return st
	}
	idOf := func(st *sqlite.Store) usecase.ServerID {
		t.Helper()
		id, err := ServerID(ctx, st.Settings())
		if err != nil || len(id) != 64 {
			t.Fatalf("id %q: %v", id, err)
		}
		return id
	}
	st := open()
	first := idOf(st)
	if again := idOf(st); again != first {
		t.Errorf("asked again: %q, want %q", again, first)
	}
	// A backup from before the server had an id: the row isn't there, the keys are.
	before := open()
	seed, err := st.Settings().GetSetting(ctx, fileSigningKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := before.Settings().SetSetting(ctx, fileSigningKey, seed); err != nil {
		t.Fatal(err)
	}
	if got := idOf(before); got != first {
		t.Errorf("from an older backup: %q, want %q", got, first)
	}
	if err := st.ConfigureSecrets(ctx, nil, nil, map[string]string{fileSigningKey: "00"}); err != nil {
		t.Fatal(err)
	}
	if renewed := idOf(st); renewed != first {
		t.Errorf("after its keys were renewed: %q, want %q", renewed, first)
	}
	if other := idOf(open()); other == first {
		t.Error("a new database has the id of another")
	}
	// A server that announced itself on the network has one already.
	announced := open()
	if err := announced.Settings().SetSetting(ctx, "discovery_server_id", string(first)+"x"); err != nil {
		t.Fatal(err)
	}
	if got, err := ServerID(ctx, announced.Settings()); err != nil || got != first+"x" {
		t.Errorf("announced: %q, %v", got, err)
	}
}
