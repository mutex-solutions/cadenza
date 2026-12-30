package postgres

import (
	"context"
	"io"
	"net"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// line passes a server's connections on to the database until it is cut.
type line struct {
	ln     net.Listener
	to     string
	cut    atomic.Bool
	silent atomic.Bool  // what the server says still arrives, the database's answer doesn't
	drop   atomic.Int64 // so many bytes at the end of the next answer get lost, and the line with them
	mu     sync.Mutex
	open   []net.Conn
}

func newLine(t *testing.T, to string) *line {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &line{ln: ln, to: to}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go l.pass(c)
		}
	}()
	t.Cleanup(func() { ln.Close(); l.end() })
	return l
}

func (l *line) pass(c net.Conn) {
	defer c.Close()
	if l.cut.Load() {
		return
	}
	d, err := net.Dial("tcp", l.to)
	if err != nil {
		return
	}
	defer d.Close()
	l.mu.Lock()
	l.open = append(l.open, c, d)
	l.mu.Unlock()
	go func() { _, _ = io.Copy(d, c); d.Close() }()
	buf := make([]byte, 32<<10)
	for {
		n, err := d.Read(buf)
		if err != nil || l.silent.Load() {
			return
		}
		drop := int(l.drop.Swap(0))
		if _, err := c.Write(buf[:max(0, n-drop)]); err != nil || drop > 0 {
			return
		}
	}
}

func (l *line) end() {
	l.cut.Store(true)
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, c := range l.open {
		c.Close()
	}
	l.open = nil
}

// openAwayStore opens a store of the test's own through a line it can cut.
// admin changes the store's database and role.
func openAwayStore(t *testing.T) (s *Store, l *line, admin func(format string)) {
	t.Helper()
	u, err := url.Parse(openPlainRole(t))
	if err != nil {
		t.Fatal(err)
	}
	database, role := u.Path[1:], u.User.Username()
	l = newLine(t, u.Host)
	u.Host = l.ln.Addr().String()
	s, err = Open(context.Background(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, l, func(what string) {
		t.Helper()
		target := map[string]string{"D": "ALTER DATABASE " + database, "R": "ALTER ROLE " + role}[what[:1]]
		storetest.PostgresExec(t, os.Getenv("CADENZA_TEST_POSTGRES"), target+what[1:])
	}
}

// fresh has the pool drop its idle connections and open n new ones.
func fresh(t *testing.T, s *Store, n int) {
	t.Helper()
	s.p.Write.SetMaxIdleConns(0)
	s.p.Write.SetMaxIdleConns(10)
	for range n {
		c, err := s.p.Write.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
	}
}

func wantAway(t *testing.T, when string, err error, reason string) {
	t.Helper()
	if !kernel.Is(err, kernel.KindUnavailable) || !kernel.HasReason(err, reason) {
		t.Fatalf("%s: %v", when, err)
	}
}

func TestNoConnectionLeftIsAway(t *testing.T) {
	s, _, admin := openAwayStore(t)
	ctx := context.Background()
	admin("R CONNECTION LIMIT 1") // the writer lock's connection has it
	fresh(t, s, 0)
	_, err := s.Settings().GetSetting(ctx, "k")
	wantAway(t, "read", err, kernel.ReasonDatabaseAway)
	wantAway(t, "write", s.Settings().SetSetting(ctx, "k", "1"), kernel.ReasonDatabaseAway)
	admin("R CONNECTION LIMIT -1")
	if err := s.Settings().SetSetting(ctx, "k", "1"); err != nil {
		t.Fatalf("with connections again: %v", err)
	}
}

func TestADatabaseThatWentIsAway(t *testing.T) {
	s, l, _ := openAwayStore(t)
	ctx := context.Background()
	fresh(t, s, 4)
	l.end()
	for range 6 { // the connections it had, then new ones
		_, err := s.Settings().GetSetting(ctx, "k")
		wantAway(t, "read", err, kernel.ReasonDatabaseAway)
	}
	err := s.Access().InTx(ctx, func(access.Repo) error { return nil })
	wantAway(t, "transaction", err, kernel.ReasonDatabaseAway)
	l.cut.Store(false)
	if err := s.Settings().SetSetting(ctx, "k", "1"); err != nil {
		t.Fatalf("back again: %v", err)
	}
}

// A commit whose answer got lost may have been stored, and the error says so.
func TestACommitWithoutAnAnswerIsUnsure(t *testing.T) {
	s, l, _ := openAwayStore(t)
	ctx := context.Background()
	err := s.Access().InTx(ctx, func(access.Repo) error { l.silent.Store(true); return nil })
	wantAway(t, "commit", err, kernel.ReasonDatabaseAwayUnsure)
	l.silent.Store(false)
	for range 2 { // the pool asks a new connection whether it is there before it uses it again
		if err := s.Settings().SetSetting(ctx, "k", "1"); err != nil {
			t.Fatalf("back again: %v", err)
		}
	}
	l.silent.Store(true)
	wantAway(t, "a write of its own", s.Settings().SetSetting(ctx, "k", "2"), kernel.ReasonDatabaseAwayUnsure)
}

// A statement that stores something and returns a row says that it may be
// stored, wherever its answer is cut: before the row, after it, or before the
// database's last word. One that never went out was not stored.
func TestARowWithoutItsEndIsUnsure(t *testing.T) {
	// The end of an answer: CommandComplete "INSERT 0 1" (16 bytes), ReadyForQuery (6).
	for name, drop := range map[string]int64{"no answer": 1 << 20, "half a row": 25, "the row only": 22, "all but the last word": 6} {
		t.Run(name, func(t *testing.T) {
			s, l, _ := openAwayStore(t)
			ctx := context.Background()
			add := func() error { return s.Access().AppendEvent(ctx, &eventlogdomain.Event{Owner: "o", Kind: "k"}) }
			must(t, add()) // the statement is prepared from here on
			l.drop.Store(drop)
			wantAway(t, "event", add(), kernel.ReasonDatabaseAwayUnsure)
			wantRows(t, s, "events", 2)

			for _, id := range []string{"a", "b"} {
				must(t, s.Access().CreateStep(ctx, &access.Step{IDHash: id, Kind: "k"}))
			}
			_, err := s.Access().TakeStep(ctx, "k", "a")
			must(t, err)
			l.drop.Store(drop)
			_, err = s.Access().TakeStep(ctx, "k", "b")
			wantAway(t, "sign-in step", err, kernel.ReasonDatabaseAwayUnsure)
			wantRows(t, s, "signin_steps", 0)

			l.end()
			wantAway(t, "event without a line", func() error { fresh(t, s, 0); return add() }(), kernel.ReasonDatabaseAway)
			l.cut.Store(false)
			wantRows(t, s, "events", 2)
		})
	}
}

// In a transaction the same statement is rolled back, and a read stores
// nothing: both say to try again.
func TestALostRowThatStoredNothingIsAway(t *testing.T) {
	s, l, _ := openAwayStore(t)
	ctx := context.Background()
	add := func(r access.Repo) error { return r.AppendEvent(ctx, &eventlogdomain.Event{Owner: "o", Kind: "k"}) }
	must(t, s.Access().InTx(ctx, add))
	err := s.Access().InTx(ctx, func(r access.Repo) error { l.drop.Store(6); return add(r) })
	wantAway(t, "in a transaction", err, kernel.ReasonDatabaseAway)
	wantRows(t, s, "events", 1)
	must(t, s.Settings().SetSetting(ctx, "k", "1"))
	_, err = s.Settings().GetSetting(ctx, "k")
	must(t, err)
	l.drop.Store(6)
	_, err = s.Settings().GetSetting(ctx, "k")
	wantAway(t, "read", err, kernel.ReasonDatabaseAway)
}

func wantRows(t *testing.T, s *Store, table string, want int) {
	t.Helper()
	var n int
	var err error
	for range 2 { // the pool may first find that its connection has gone
		if err = s.p.Read.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err == nil {
			break
		}
	}
	must(t, err)
	if n != want {
		t.Fatalf("%d rows in %s, want %d", n, table, want)
	}
}

// A statement that is wrong is a fault, also on a database that works.
func TestAWrongStatementIsNotAway(t *testing.T) {
	s, _, _ := openAwayStore(t)
	if _, err := s.p.Write.Exec("DROP TABLE settings"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Settings().GetSetting(context.Background(), "k"); !kernel.Is(err, kernel.KindInternal) {
		t.Fatalf("got %v", err)
	}
}
