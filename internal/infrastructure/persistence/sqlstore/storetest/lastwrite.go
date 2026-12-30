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
			t.Errorf("%s counted as a write: %v, then %v", what, last, got)
			last = got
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
	_, eventErr := s.Access().AppendEventForAll(ctx, e, e)
	must(t, eventErr)
	later("a write returning a list")
	abort := errors.New("abort")
	if err := s.Access().InTx(ctx, func(r access.Repo) error {
		if err := r.AppendEvent(ctx, &e); err != nil {
			return err
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	same("a rolled back event")
	must(t, s.Access().InTx(ctx, func(access.Repo) error { return nil }))
	same("an empty transaction")
	a := s.Access()
	must(t, a.InTx(ctx, func(r access.Repo) error {
		_, err := r.GetSigninDevice(ctx, "missing")
		wantNotFound(t, err)
		return nil
	}))
	same("a read-only transaction")
	must(t, a.DeleteSteps(ctx, access.StepAppCode))
	same("a delete matching nothing")
	step := &access.Step{IDHash: "step", Kind: access.StepAppCode, Data: []byte("{}"), CreatedAt: t0, ExpiresAt: t0}
	must(t, a.InTx(ctx, func(r access.Repo) error {
		must(t, r.CreateStep(ctx, step))
		same("an uncommitted insert")
		return nil
	}))
	later("a committed insert")
	if _, err := s.Settings().GetSetting(ctx, "vapid"); err != nil {
		t.Fatal(err)
	}
	same("a read")
	refused := errors.New("refused")
	if err := s.Access().InTx(ctx, func(r access.Repo) error {
		_, err := r.TakeStep(ctx, step.Kind, step.IDHash)
		must(t, err)
		return refused
	}); !errors.Is(err, refused) {
		t.Fatal(err)
	}
	same("a transaction taken back")
	_, err := a.TakeStep(ctx, step.Kind, step.IDHash)
	must(t, err)
	later("DELETE RETURNING")
	_, err = a.TakeStep(ctx, step.Kind, step.IDHash)
	wantNotFound(t, err)
	same("DELETE RETURNING without a row")
	must(t, a.CreateStep(ctx, step))
	later("a standalone insert")
	must(t, a.InTx(ctx, func(r access.Repo) error {
		_, err := r.TakeStep(ctx, step.Kind, step.IDHash)
		return err
	}))
	later("committed DELETE RETURNING")
}
