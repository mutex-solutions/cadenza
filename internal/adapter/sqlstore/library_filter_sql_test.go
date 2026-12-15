package sqlstore

import "testing"

// A question mark written into a quoted string or name is not a mark: only
// the bare ones are numbered, in order.
func TestFinishNumbersOnlyBareMarks(t *testing.T) {
	b := &sqlBuilder{d: Postgres}
	sql := `SELECT '?', 'it''s ?', "a?b", ` + b.arg(1) + ` WHERE x = ` + b.arg(2) + ` AND y = 'why?' AND z = ` + b.arg(3)
	got := b.finish(sql)
	want := `SELECT '?', 'it''s ?', "a?b", $1 WHERE x = $2 AND y = 'why?' AND z = $3`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if len(b.args) != 3 {
		t.Fatalf("%d args", len(b.args))
	}
}

// SQLite takes ? as it is.
func TestFinishLeavesSQLiteAlone(t *testing.T) {
	b := &sqlBuilder{d: SQLite}
	sql := `SELECT '?', ` + b.arg(1)
	if got := b.finish(sql); got != sql {
		t.Fatalf("got %s", got)
	}
}
