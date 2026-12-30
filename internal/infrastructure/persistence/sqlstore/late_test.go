package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
)

type liteCode int

func (c liteCode) Error() string { return "sqlite" }
func (c liteCode) Code() int     { return int(c) }

type pgCode string

func (c pgCode) Error() string    { return "postgres" }
func (c pgCode) SQLState() string { return string(c) }

func TestIsLate(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want bool
	}{
		{context.DeadlineExceeded, true},
		{fmt.Errorf("set setting: %w", context.DeadlineExceeded), true},
		{liteCode(5), true},
		{liteCode(517), true}, // SQLITE_BUSY_SNAPSHOT
		{liteCode(6), true},
		{fmt.Errorf("set setting: %w", liteCode(9)), true},
		{pgCode("57014"), true},
		{fmt.Errorf("set setting: %w", pgCode("55P03")), true},
		{nil, false},
		{context.Canceled, false},
		{errors.New("connection refused"), false},
		{liteCode(8), false},    // read-only
		{liteCode(4874), false}, // disk I/O error
		{liteCode(11), false},   // damaged
		{liteCode(13), false},   // full
		{pgCode("25006"), false},
		{pgCode("53100"), false},
		{pgCode("57P01"), false},
	} {
		if got := IsLate(tt.err); got != tt.want {
			t.Errorf("IsLate(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

// NOWAIT gives the same SQLSTATE as an expired lock wait, without a timer.
func TestSettingLockIsLate(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TABLE health_setting_test (value text)`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec(`DROP TABLE health_setting_test`); err != nil {
			t.Error(err)
		}
	}()
	hold, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Rollback()
	if _, err = hold.Exec(`LOCK TABLE health_setting_test IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	probe, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer probe.Rollback()
	if _, err = probe.Exec(`LOCK TABLE health_setting_test IN ROW EXCLUSIVE MODE NOWAIT`); !IsLate(err) {
		t.Fatalf("expected a lock wait, got %v", err)
	}
}
