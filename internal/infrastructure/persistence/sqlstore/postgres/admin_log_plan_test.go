package postgres

import (
	"encoding/json"
	"math"
	"testing"
)

// A page of the admins' log is read backward from the index of its times:
// among thousands of entries it reads about as many as it gives.
func TestAPageOfTheAdminLogReadsNoWholeTable(t *testing.T) {
	s := openTest(t)
	for _, query := range []string{
		`INSERT INTO admin_log (id, at, actor, action, target, detail)
		 SELECT 'al_' || n, n / 3, 'o_1', 'quota', 'o_2', '' FROM generate_series(1, 5000) n`,
		`ANALYZE admin_log`,
	} {
		if _, err := s.p.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	const page = 51
	var raw []byte
	err := s.p.QueryRowContext(t.Context(), "EXPLAIN (ANALYZE, FORMAT JSON) "+statement("ListAdminActions"), int64(math.MaxInt64), "", page).Scan(&raw)
	if err != nil {
		t.Fatal(err)
	}
	var plans []struct{ Plan logStep }
	if err := json.Unmarshal(raw, &plans); err != nil {
		t.Fatal(err)
	}
	read := plans[0].Plan.reads("admin_log")
	if read == nil || read.Index != "admin_log_at" || read.Rows > page+10 {
		t.Errorf("a page of %d entries reads %+v: %s", page, read, raw)
	}
}

type logStep struct {
	Table string  `json:"Relation Name"`
	Index string  `json:"Index Name"`
	Rows  float64 `json:"Actual Rows"`
	Plans []logStep
}

// reads is the step that reads table.
func (s *logStep) reads(table string) *logStep {
	if s.Table == table {
		return s
	}
	for i := range s.Plans {
		if found := s.Plans[i].reads(table); found != nil {
			return found
		}
	}
	return nil
}
