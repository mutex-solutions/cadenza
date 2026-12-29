package main

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

// fillAll fills the empty tables of a site and names those that still have no row.
func fillAll(t *testing.T, s site) (tables, map[string]error) {
	t.Helper()
	none, err := s.fillRest(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return read(t, s), none
}

func TestTablesNothingFilledGetRowsAndTheOthersNone(t *testing.T) {
	s := upgradedSite(t)
	must(t, s, `CREATE TABLE share_invites (id TEXT PRIMARY KEY, used BOOLEAN NOT NULL, tries BIGINT NOT NULL, ends_at BIGINT NOT NULL, hash BLOB)`,
		`CREATE TABLE signin_settings (id BIGINT PRIMARY KEY CHECK (id = 1), code TEXT NOT NULL)`)
	all, none := fillAll(t, s)
	if len(all["share_invites"].rows) != restRows || len(all["signin_settings"].rows) != 1 || len(all["threads"].rows) != 3 || len(all.empty())+len(none) != 0 {
		t.Errorf("%d invites, %d settings, %d threads, still empty: %v, %v", len(all["share_invites"].rows), len(all["signin_settings"].rows), len(all["threads"].rows), all.empty(), none)
	}
}

func TestEveryTableOfTodaysSchemaGetsRowsItsRulesAccept(t *testing.T) {
	s, err := newSite(t.Context(), t.TempDir(), "today", nil)
	if err != nil {
		t.Fatal(err)
	}
	migrated.File(t, s.file())
	all, none := fillAll(t, s)
	if len(all) < 90 || len(all.empty())+len(none) != 0 {
		t.Errorf("%d tables, without a row: %v", len(all), none)
	}
	db, err := s.open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if broken, err := column(t.Context(), db, `SELECT DISTINCT "table" FROM pragma_foreign_key_check`); len(broken) > 0 || err != nil {
		t.Errorf("rows that name no parent: %v, %v", broken, err)
	}
	sealed := map[bool]int{}
	for _, r := range all["key_requests"].rows {
		sealed[r["sealed"] != nil]++
	}
	if sealed[true] == 0 || sealed[false] == 0 {
		t.Errorf("requests for a key, sealed or not: %v", sealed)
	}
}

func TestARowNamesParentsThatAreThere(t *testing.T) {
	s := upgradedSite(t)
	must(t, s, `CREATE TABLE a_joins (link_id TEXT NOT NULL REFERENCES b_links, place BIGINT NOT NULL, thread_id TEXT NOT NULL UNIQUE REFERENCES threads(id), PRIMARY KEY (link_id, place))`,
		`CREATE TABLE b_links (id TEXT PRIMARY KEY, thread_id TEXT NOT NULL REFERENCES threads(id))`)
	all, none := fillAll(t, s)
	// No more than there are threads: each joins once.
	if len(all["b_links"].rows) != restRows || len(all["a_joins"].rows) != 3 || len(none) != 0 {
		t.Errorf("%d links, %d joins, without a row: %v", len(all["b_links"].rows), len(all["a_joins"].rows), none)
	}
}

func TestAColumnThatMayBeNullIsBoth(t *testing.T) {
	s := upgradedSite(t)
	must(t, s, `CREATE TABLE a_notes (id TEXT PRIMARY KEY, note TEXT, seen_at BIGINT)`)
	all, _ := fillAll(t, s)
	for _, column := range []string{"note", "seen_at"} {
		set := map[bool]int{}
		for _, r := range all["a_notes"].rows {
			set[r[column] != nil]++
		}
		if set[true] == 0 || set[false] == 0 {
			t.Errorf("%s, set or not: %v", column, set)
		}
	}
}

func TestATableThatAcceptsNoMadeRowIsNamedAndTheOthersAreFilled(t *testing.T) {
	s := upgradedSite(t)
	must(t, s, `CREATE TABLE a_hashes (hash TEXT NOT NULL CHECK (length(hash) = 64))`, `CREATE TABLE b_plain (id TEXT PRIMARY KEY)`,
		`CREATE TABLE c_both (id TEXT NOT NULL REFERENCES threads(id) REFERENCES b_plain(id))`) // no thread has the id of a b_plain
	all, none := fillAll(t, s)
	if got := slices.Sorted(maps.Keys(none)); !slices.Equal(got, []string{"a_hashes", "c_both"}) {
		t.Fatalf("without a row: %v", none)
	}
	if !strings.Contains(none["a_hashes"].Error(), "CHECK") || !strings.Contains(none["c_both"].Error(), "FOREIGN KEY") {
		t.Errorf("the reasons: %v", none)
	}
	if len(all["b_plain"].rows) != restRows {
		t.Errorf("%d rows in the other table", len(all["b_plain"].rows))
	}
}

func TestMadeTimesLieAhead(t *testing.T) {
	for _, name := range []string{"created_at", "held_until"} {
		if ms, err := strconv.ParseInt(madeValue(name, "bigint", 1), 10, 64); err != nil || time.UnixMilli(ms).Before(time.Now()) {
			t.Errorf("%s: %d, %v", name, ms, err)
		}
	}
}

func TestTheConditionsOfAChecksText(t *testing.T) {
	for sql, want := range map[string][]string{
		`CREATE TABLE a (id BIGINT CHECK (id = 1), b TEXT, CHECK (b IN ('x)', 'y') OR (b IS NULL)))`: {`id = 1`, `b IN ('x)', 'y') OR (b IS NULL)`},
		`CHECK (((sealed IS NULL) OR (state = 'sent'::text)))`:                                       {`((sealed IS NULL) OR (state = 'sent'::text))`},
		"CREATE TABLE a (b TEXT -- the owner's, CHECK (it)\n)":                                       nil,
	} {
		if got := checksIn(sql); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", sql, got, want)
		}
	}
	s := shape{checks: []string{`((sealed IS NULL) OR (state = 'sent'::text))`, `(people > 0)`}}
	for name, c := range map[string]struct {
		field field
		want  []string
	}{
		"text":   {field{name: "state", kind: "text"}, []string{"'made state 3'", "'sent'"}},
		"null":   {field{name: "sealed", kind: "text", null: true}, []string{"'made sealed 3'", "NULL", "'sent'"}},
		"number": {field{name: "people", kind: "bigint"}, []string{"3", "0", "1", "-1"}},
		"free":   {field{name: "note", kind: "text"}, []string{"'made note 3'"}},
		"used":   {field{name: "used_at", kind: "bigint", null: true}, []string{"NULL"}},
	} {
		if got := s.choices(c.field, 3); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
