package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAlarmsAreTheErrorsInTheLogEachOnce(t *testing.T) {
	log := filepath.Join(t.TempDir(), "server.log")
	lines := `10:17:02  INFO   GET /api/v1/library  200  4.09ms
10:17:03  ERROR  the copy c_aaaaaaaaaaaa was not kept
10:17:04  ERROR  the copy c_bbbbbbbbbbbb was not kept
time=2026-12-25T10:17:05Z level=ERROR msg="no room"
10:17:06  INFO   a title with the word ERROR and panic in it
panic: nil map
`
	if err := os.WriteFile(log, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	want := []string{"the copy c_aaaaaaaaaaaa was not kept", `msg="no room"`, "nil map"}
	if got := alarms(log); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
