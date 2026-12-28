//go:build unix

package keys

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/devtools/keymarker"
)

// lookForTheKey runs at the end of every test, while the server still runs: the
// key is in nothing that they said, sent through the server or stored.
func (w *world) lookForTheKey() {
	w.Helper()
	if w.postgres != "" {
		w.write("said/postgres", w.rows())
	}
	m, err := keymarker.New(theKey)
	if err != nil {
		w.Fatal(err)
	}
	found, read, err := m.Files(w.dir)
	if err != nil || read < 6 {
		w.Errorf("looked through %d files: %v", read, err)
	}
	for _, place := range found {
		w.Error(place)
	}
}

// rows is every row PostgreSQL has, as text.
func (w *world) rows() string {
	w.Helper()
	db := w.sql()
	tables, err := db.QueryContext(always, `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`)
	if err != nil {
		w.Fatal(err)
	}
	defer tables.Close()
	var b strings.Builder
	for tables.Next() {
		var name string
		if err := tables.Scan(&name); err != nil {
			w.Fatal(err)
		}
		rows, err := db.QueryContext(always, fmt.Sprintf(`SELECT t::text FROM %q t`, name))
		if err != nil {
			w.Fatal(err)
		}
		for rows.Next() {
			var text string
			if err := rows.Scan(&text); err != nil {
				w.Fatal(err)
			}
			b.WriteString(name + " " + text + "\n")
		}
		if err := rows.Err(); err != nil {
			w.Fatal(err)
		}
		rows.Close()
	}
	if err := tables.Err(); err != nil {
		w.Fatal(err)
	}
	return b.String()
}

// The search itself finds the key where it is: in a log, and in the database.
func TestTheSearchFindsTheKey(t *testing.T) {
	onDatabases(t, func(t *testing.T, w *world) {
		m, err := keymarker.New(theKey)
		if err != nil {
			t.Fatal(err)
		}
		look := func() int {
			if w.postgres != "" {
				w.write("said/postgres", w.rows())
			}
			found, _, err := m.Files(w.dir)
			if err != nil {
				t.Fatal(err)
			}
			return len(found)
		}
		if look() != 0 {
			t.Error("it is found before it is there")
		}
		w.write("said/leak", "it was "+theKey)
		if look() == 0 {
			t.Error("a log with the key is not found")
		}
		w.write("said/leak", "")
		w.exec(`UPDATE owners SET password_hash = '` + theKey + `'`)
		if look() == 0 {
			t.Error("a row with the key is not found")
		}
		w.exec(`UPDATE owners SET password_hash = ''`)
		if w.postgres == "" {
			w.server.kill()
			w.exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
			w.exec(`VACUUM`)
			w.exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
		}
		_ = os.Remove(w.at("said/leak")) //nolint:gosec // the test's own folder
	})
}
