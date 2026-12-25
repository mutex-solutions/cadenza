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

// A value named in many places is bound once: its later marks carry its
// number on both engines, and the marks after them go on counting.
func TestSameBindsAValueOnce(t *testing.T) {
	for d, want := range map[Dialect]string{
		SQLite:   `a = ? AND b = ? AND c = ?1 AND d = ? AND e = ?2 AND f = '?1'`,
		Postgres: `a = $1 AND b = $2 AND c = $1 AND d = $3 AND e = $2 AND f = '?1'`,
	} {
		b := &sqlBuilder{d: d}
		sql := `a = ` + b.same("o") + ` AND b = ` + b.same(int64(7)) + ` AND c = ` + b.same("o") + ` AND d = ` + b.arg("o") +
			` AND e = ` + b.same(int64(7)) + ` AND f = '?1'`
		if got := b.finish(sql); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
		if len(b.args) != 3 {
			t.Errorf("%d arguments, want 3", len(b.args))
		}
	}
}
