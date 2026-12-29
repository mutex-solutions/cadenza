package sqlstore

import (
	"database/sql"
	"fmt"
	"maps"
	"strings"
	"testing"
)

// Everybody of before is found by their handle and name after the upgrade,
// in more than one batch.
func TestPeopleOfBeforeAreFound(t *testing.T) {
	eachEngine(t, "cadenza_people_search_test", func(t *testing.T, d *sql.DB, engine string) {
		if err := MigrateTo(t.Context(), d, engine, 84); err != nil {
			t.Fatal(err)
		}
		rows := make([]string, 0, wordsBatch+3)
		for i := range wordsBatch {
			rows = append(rows, fmt.Sprintf(`('o_%d', 'p%d', 'Person', '', '')`, i, i))
		}
		rows = append(rows, `('x_mai', 'mai.tran', 'Trần Thị Mai', '', '')`, `('x_mail', 'bao', 'bao@example.com', '', '')`, `('x_none', '', '', '', '')`)
		exec(t, d, engine, `INSERT INTO share_profiles (owner_id, handle, name, email, who_can_send) VALUES `+strings.Join(rows, ", "))
		if err := MigrateTo(t.Context(), d, engine, 85); err != nil {
			t.Fatal(err)
		}
		got := pairs(t, d, `SELECT owner_id, search_words FROM share_profiles WHERE owner_id LIKE 'x%' OR owner_id IN ('o_0', 'o_499')`)
		want := map[string]string{"x_mai": " mai tran thi", "x_mail": " bao", "x_none": "", "o_0": " p0 person", "o_499": " p499 person"}
		if !maps.Equal(got, want) {
			t.Errorf("the words are %q, want %q", got, want)
		}
		var left int
		if err := d.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM share_profiles WHERE search_words = ''`).Scan(&left); err != nil || left != 1 {
			t.Errorf("%d people without words, want 1: %v", left, err)
		}
	})
}
