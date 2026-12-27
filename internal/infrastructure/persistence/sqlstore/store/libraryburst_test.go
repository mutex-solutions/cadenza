package store

import (
	"context"
	"database/sql/driver"
	"sync/atomic"
	"testing"
	"testing/synctest"

	_ "modernc.org/sqlite"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Hold the first snapshot open while two more pages arrive. Those two must
// see the next snapshot, not the first one, and need only one read together.
func TestLibraryBurstReadsFreshCopiesOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hold := make(chan struct{})
		var calls atomic.Int64
		db, err := sqlstore.OpenDB("sqlite", ":memory:", func(d driver.Driver) driver.Driver { return copyDriver{d, hold, &calls} })
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		a := libraryStore{s: &Store{p: sqlstore.SerialWriter(db, db, 4)}}
		read := func(owner kernel.OwnerID, limit int) <-chan int {
			done := make(chan int, 1)
			go func() {
				n := &library.ReceivedCount{}
				q := library.PageQuery{Limit: limit, Filter: library.Filter{Received: n}}
				rows, err := a.sharedRowsForPage(t.Context(), owner, q)
				if err != nil || len(rows) != 1 || rows[0].ID != string(owner) || !n.Known {
					t.Errorf("copies: %v, %v, %v", rows, n, err)
				}
				done <- n.Total
			}()
			synctest.Wait()
			return done
		}
		first := read("one", 51)
		second := read("one", 51)
		third := read("one", 51)
		close(hold)
		got := []int{<-first, <-second, <-third}
		if got[0] != 1 || got[1] != 2 || got[2] != 2 {
			t.Errorf("copy snapshots %v, want [1 2 2]", got)
		}
		if next := <-read("one", 51); next != 3 {
			t.Errorf("later page read snapshot %d, want 3", next)
		}
	})
}

type copyDriver struct {
	driver.Driver
	hold  <-chan struct{}
	calls *atomic.Int64
}

func (d copyDriver) Open(name string) (driver.Conn, error) {
	c, err := d.Driver.Open(name)
	return copyConn{c, d}, err
}

type copyConn struct {
	driver.Conn
	d copyDriver
}

func (c copyConn) QueryContext(ctx context.Context, _ string, args []driver.NamedValue) (driver.Rows, error) {
	n := c.d.calls.Add(1)
	if n == 1 {
		<-c.d.hold
	}
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, `SELECT ?, '', '', '', 1, 1, 1, '', '', '', ?`, []driver.NamedValue{args[0], {Ordinal: 2, Value: n}})
}
