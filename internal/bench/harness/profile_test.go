package harness

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// An action's statements are its own, whenever it is measured: neither what
// the server does for others meanwhile, as the check of an open stream's
// sign-in, nor the last use of a sign-in, a machine or a session, which is
// written once a minute.
func TestStatementsPerCallDoNotDependOnTheClock(t *testing.T) {
	traces := t.TempDir()
	t.Setenv(TraceEnv, traces)
	ctx := t.Context()
	o := smallOptions(t)
	s, err := open(ctx, o, Engine{Name: "sqlite"}, "clock")
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	db, err := sql.Open("sqlite", filepath.Join(o.WorkDir, "sqlite-clock", "cadenza.db")+"?_pragma=busy_timeout(10000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	run := func(stmt string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"usage", "post"} {
		action, ok := byName(name)
		if !ok {
			t.Fatalf("no action %s", name)
		}
		measure := func(before func()) *result.Cost {
			t.Helper()
			a := action
			a.Call = func(w *World, i int) Call {
				if i > 0 {
					before()
				}
				return action.Call(w, i)
			}
			c, err := profile(ctx, s.env, s.w, a, 2)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		alone := measure(func() {}).Queries
		if alone < 1 {
			t.Fatalf("%s: %.1f statements a call", name, alone)
		}
		if n := measure(func() {
			if err := serveDirect(context.WithoutCancel(ctx), s.env.Handler, Call{Method: "GET", Path: "/api/v1/me", Token: s.w.owner}); err != nil {
				t.Fatal(err)
			}
		}).Queries; n != alone {
			t.Errorf("%s: %.1f statements a call beside another one, want %.1f", name, n, alone)
		}
		if n := measure(func() {
			run(`UPDATE signin_devices SET last_used_at = last_used_at - 120000`)
			run(`UPDATE machines SET last_seen_at = last_seen_at - 120000`)
			run(`UPDATE agent_sessions SET last_used_at = last_used_at - 120000`)
		}).Queries; n != alone {
			t.Errorf("%s: %.1f statements a call when the last use is written, want %.1f", name, n, alone)
		}
	}
	if files, err := os.ReadDir(traces); err != nil || len(files) != 0 {
		t.Fatalf("tests must leave benchmark traces alone: %v, %v", files, err)
	}
}
