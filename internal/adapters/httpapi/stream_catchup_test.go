package httpapi_test

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// memEnv is an API over a log and bus the test controls.
type memEnv struct {
	*harness
	owner kernel.OwnerID
	tok   string
	log   *memLog
	bus   *eventlog.Bus
}

// newMemEnv commits events first..last for the owner and seeds the bus with
// released.
func newMemEnv(t *testing.T, first, last, released int64) *memEnv {
	t.Helper()
	e := testkit.New(t)
	owner, tok := e.Owner(t)
	m := &memEnv{owner: owner, tok: tok, log: &memLog{}, bus: eventlog.NewBus(released)}
	for seq := first; seq <= last; seq++ {
		m.log.commit(m.ev(seq))
	}
	srv := httptest.NewServer(httpapi.New(httpapi.Deps{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts, Library: e.Library, Sharing: e.Sharing, Legal: e.Legal, Files: e.Files, Catalog: e.Catalog,
		Notify: e.Notify, FileShare: e.FileShare, Events: m.log, Bus: m.bus, Clock: kernel.SystemClock{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}))
	t.Cleanup(srv.Close) // after the clients disconnect (cleanups run last first)
	m.harness = &harness{Env: e, srv: srv}
	return m
}

func (m *memEnv) ev(seq int64) eventlogdomain.Event {
	return eventlogdomain.Event{Seq: seq, Owner: m.owner, Kind: spec.EventPostAdded}
}

// commit appends seq through a batch, commits it to the log, then to the bus.
func (m *memEnv) commit(t *testing.T, seq int64) {
	t.Helper()
	b := m.bus.Batch()
	if _, err := b.Append(ctx, numbered(seq), m.ev(seq)); err != nil {
		t.Fatal(err)
	}
	m.log.commit(m.ev(seq))
	b.Commit()
}

// A resume far behind reads several pages of the log, stops at From, then
// carries on live without a repeat.
func TestStreamCatchUpReadsSeveralPagesUpToFrom(t *testing.T) {
	const last = 1234 // more than two pages
	m := newMemEnv(t, 1, last, last)
	c := openStream(t, m.srv.URL, m.tok, 1)
	want := make([]int64, 0, last)
	for seq := int64(2); seq <= last; seq++ {
		want = append(want, seq)
	}
	c.want(t, want...)
	m.commit(t, last+1)
	c.want(t, last+1)
}

// A client too far behind gets a reset; the cursor it restarts from must
// never be past a number that may still commit.
func TestEventsResetLastIsAtMostReleased(t *testing.T) {
	m := newMemEnv(t, 10, 20, 20)
	open := m.bus.Batch()
	if _, err := open.Append(ctx, numbered(21), m.ev(21)); err != nil {
		t.Fatal(err)
	}
	m.commit(t, 22) // committed, but held behind 21
	var list spec.EventList
	m.mustCall(t, "GET", "/api/v1/events?after=3", m.tok, nil, &list)
	if !list.Reset || list.Last != 20 {
		t.Fatalf("reset while 21 is open: %+v, want Last = released (20), not latest (22)", list)
	}
	m.log.commit(m.ev(21))
	open.Commit()
	m.mustCall(t, "GET", "/api/v1/events?after=3", m.tok, nil, &list)
	if !list.Reset || list.Last != 22 {
		t.Fatalf("reset once settled: %+v, want Last = latest (22)", list)
	}
}

// When the owner's latest change is below the released number (other owners
// wrote since), the reset cursor is the owner's latest.
func TestEventsResetLastIsOwnersLatestWhenLower(t *testing.T) {
	m := newMemEnv(t, 10, 20, 50)
	var list spec.EventList
	m.mustCall(t, "GET", "/api/v1/events?after=3", m.tok, nil, &list)
	if !list.Reset || list.Last != 20 {
		t.Fatalf("reset %+v, want Last = latest (20)", list)
	}
}
