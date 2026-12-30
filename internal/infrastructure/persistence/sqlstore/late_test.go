package sqlstore

import (
	"context"
	"errors"
	"fmt"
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
