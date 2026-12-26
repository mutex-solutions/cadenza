package sqlcount

import (
	"strings"
	"testing"
)

func TestCountingDoesNotAllocateForStatementWords(t *testing.T) {
	var c Call
	query := "-- name: FindRows :many\nSELECT " + strings.Repeat("field, ", 500) + "id FROM entries"
	if n := testing.AllocsPerRun(100, func() { c.count(query) }); n != 0 {
		t.Errorf("count allocated %.0f times per statement, want 0", n)
	}
	before := c.Statements()
	for _, q := range []string{"-- name: SigninTouchDevice :exec", "\n--\tname:  TouchMachine :exec", "-- name: TouchAgentSession", query, "SELECT 1", "-- name:", "-- name: TouchMachineAgain :exec"} {
		c.count(q)
	}
	if n := c.Statements() - before; n != 4 {
		t.Errorf("counted %d statements, want 4", n)
	}
}
