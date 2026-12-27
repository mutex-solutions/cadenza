package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"
)

// columnsOf are a table's columns, sorted; none when there is no such table.
func columnsOf(t *testing.T, d *sql.DB, engine, table string) []string {
	t.Helper()
	q := `SELECT name FROM pragma_table_info($1)`
	if engine == "postgres" {
		q = `SELECT column_name FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1`
	}
	rows, err := d.Query(q, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func sorted(names ...string) []string {
	slices.Sort(names)
	return names
}

// Migration 77 adds the two tables about keys for agents, empty, and what a
// device says it can show. A device registered before it can't.
func TestAgentKeysMigration(t *testing.T) {
	eachEngine(t, "cadenza_agent_keys_migration_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 76); err != nil {
			t.Fatal(err)
		}
		if got := append(columnsOf(t, d, engine, "key_helpers"), columnsOf(t, d, engine, "key_requests")...); len(got) != 0 {
			t.Fatalf("before the migration: %v", got)
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO devices (id, owner_id, provider, token, name, created_at, last_ok_at)
			VALUES ('d_old', 'o_1', 'relay', '"h"', 'Pixel', 1, 1)`); err != nil {
			t.Fatal(err)
		}
		if err := MigrateTo(ctx, d, engine, 77); err != nil {
			t.Fatal(err)
		}
		for table, want := range map[string][]string{
			"key_helpers": sorted("owner_id", "machine_id", "helper_id", "verify_key", "statement", "signature", "state", "round",
				"warned", "approved_by", "unanswered", "retry_at", "created_at", "changed_at"),
			"key_requests": sorted("id", "owner_id", "machine_id", "session_id", "helper_id", "verify_key", "request", "signature",
				"asked_at", "deadline_at", "state", "result", "warned", "answered_by", "uses", "status", "last_report_missing", "sealed", "closed_at"),
		} {
			if got := columnsOf(t, d, engine, table); !slices.Equal(got, want) {
				t.Errorf("%s has %v, want %v", table, got, want)
				continue
			}
			var n int
			if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", table, n, err)
			}
		}
		if !slices.Contains(columnsOf(t, d, engine, "devices"), "keys") {
			t.Fatal("devices can't say that they show requests for keys")
		}
		var keys bool
		if err := d.QueryRowContext(ctx, `SELECT keys FROM devices WHERE id = 'd_old'`).Scan(&keys); err != nil || keys {
			t.Errorf("an old device: keys %v, %v", keys, err)
		}
		// Sealed bytes are kept only while they wait for the helper.
		put := `INSERT INTO key_requests (id, owner_id, machine_id, session_id, helper_id, verify_key, request, signature, asked_at, deadline_at, state, sealed)
			VALUES ('`
		if _, err := d.ExecContext(ctx, put+`kr_1', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, 'sent', 'x')`); err != nil {
			t.Error(err)
		}
		for _, state := range []string{"waiting", "live", "stopping", "closed"} {
			if _, err := d.ExecContext(ctx, put+`kr_`+state+`', 'o_1', 'm_1', 's_1', 'h_1', 'k', 'r', 'g', 1, 2, '`+state+`', 'x')`); err == nil {
				t.Errorf("a %s request keeps sealed bytes", state)
			}
		}
	})
}

// An account's requests go before the helpers they were made by.
func TestAccountDeletionTakesKeyRequestsFirst(t *testing.T) {
	tables := ownerTables()
	requests, helpers := slices.Index(tables, "key_requests"), slices.Index(tables, "key_helpers")
	if requests < 0 || helpers < 0 || requests > helpers {
		t.Errorf("key_requests at %d, key_helpers at %d", requests, helpers)
	}
	if once := slices.Compact(slices.Sorted(slices.Values(tables))); len(once) != len(tables) {
		t.Errorf("a table is listed twice: %v", tables)
	}
}

// Migrating a database that is up to date changes nothing: a new one and one
// that came from the last release's schema have the same columns, and rows
// about keys stay.
func TestAgentKeysMigrationRunsOnce(t *testing.T) {
	var columns [2]string
	for i, from := range []int64{0, 76} {
		eachEngine(t, "cadenza_agent_keys_twice_test", func(t *testing.T, d *sql.DB, engine string) {
			ctx := context.Background()
			if from > 0 {
				if err := MigrateTo(ctx, d, engine, from); err != nil {
					t.Fatal(err)
				}
			}
			if err := Migrate(ctx, d, engine); err != nil {
				t.Fatal(err)
			}
			if _, err := d.ExecContext(ctx, `INSERT INTO key_helpers (owner_id, machine_id, helper_id, verify_key, statement, signature, state, created_at, changed_at)
				VALUES ('o_1', 'm_1', 'h_1', 'k', 's', 'g', 'removed', 1, 1)`); err != nil {
				t.Fatal(err)
			}
			if err := Migrate(ctx, d, engine); err != nil {
				t.Fatalf("the second time: %v", err)
			}
			keyRowsStayed(t, d)
			got := fmt.Sprint(columnsOf(t, d, engine, "key_helpers"), columnsOf(t, d, engine, "key_requests"), columnsOf(t, d, engine, "devices"))
			if engine == "sqlite" {
				if i > 0 && got != columns[0] {
					t.Errorf("from %d: %s, new: %s", from, got, columns[0])
				}
				columns[i] = got
			}
		})
	}
}

// keyRowsStayed checks the one computer the test stored, and that the schema
// is up to date.
func keyRowsStayed(t *testing.T, d *sql.DB) {
	t.Helper()
	var n int
	var round int64
	var warned, approved string
	if err := d.QueryRowContext(t.Context(), `SELECT COUNT(*), MIN(round), MIN(warned), MIN(approved_by) FROM key_helpers`).Scan(&n, &round, &warned, &approved); err != nil ||
		n != 1 || round != 1 || warned != "no" || approved != "[]" {
		t.Errorf("after the second time: %d rows, round %d, warned %q, approved by %q, %v", n, round, warned, approved, err)
	}
	if v, err := SchemaVersion(t.Context(), d); err != nil || v < 77 {
		t.Errorf("schema version %d, %v", v, err)
	}
}
