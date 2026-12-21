package harness

import (
	"bytes"
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
)

// The benchmark refuses to wipe Postgres without an explicit destructive
// opt-in, and refuses system databases even with it.
func TestPostgresWipeRequiresOptIn(t *testing.T) {
	t.Setenv(DestructiveEnv, "")
	url := "postgres://localhost:5432/cadenza_bench"
	if _, err := Start(context.Background(), Engine{Name: "postgres", PostgresURL: url}, dataset.Shape{Artifacts: 1}, "", t.TempDir(), Fault{}); err == nil ||
		!strings.Contains(err.Error(), DestructiveEnv) || !strings.Contains(err.Error(), "opt-in") {
		t.Fatalf("without opt-in: %v", err)
	}
	var warn bytes.Buffer
	eng := Engine{Name: "postgres", PostgresURL: "postgres://localhost:5432/postgres", AllowDestructive: true, Warn: &warn}
	if _, err := Start(context.Background(), eng, dataset.Shape{Artifacts: 1}, "", t.TempDir(), Fault{}); err == nil ||
		!strings.Contains(err.Error(), "system database") {
		t.Fatalf("system database accepted: %v", err)
	}
}

func TestDisposableDatabase(t *testing.T) {
	bad := []string{
		"postgres://localhost:5432/",
		"postgres://localhost:5432/postgres",
		"postgres://localhost:5432/template0",
		"postgres://localhost:5432/template1",
		"host=localhost dbname=postgres user=postgres",
	}
	for _, raw := range bad {
		if _, err := disposableDatabase(raw); err == nil {
			t.Errorf("database %q was accepted", raw)
		}
	}
	good := map[string]string{
		"host=localhost dbname=cadenza_bench user=postgres": "cadenza_bench",
		"postgres://localhost:5432/cadenza_bench":           "cadenza_bench",
	}
	for raw, want := range good {
		if name, err := disposableDatabase(raw); err != nil || name != want {
			t.Errorf("disposable database %q: %q %v", raw, name, err)
		}
	}
	if got := destructiveWarning("cadenza_bench"); !strings.Contains(got, "WARNING") || !strings.Contains(got, "cadenza_bench") {
		t.Fatalf("warning %q", got)
	}
}

func TestDestructiveOptInFromEnv(t *testing.T) {
	eng := Engine{Name: "postgres", PostgresURL: "postgres://localhost:5432/cadenza_bench"}
	if err := checkDestructive(eng, func(k string) string {
		if k == DestructiveEnv {
			return "1"
		}
		return ""
	}); err != nil {
		t.Fatalf("env opt-in refused: %v", err)
	}
}

type execLog []string

func (l *execLog) ExecContext(_ context.Context, q string, _ ...any) (sql.Result, error) {
	*l = append(*l, q)
	return nil, nil
}

// After the Postgres build, the bulk load's vacuum, statistics and
// checkpoint run before the timed part, not during it.
func TestPostgresSettlesAfterTheBuild(t *testing.T) {
	var got execLog
	if err := settlePostgres(context.Background(), &got); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "; ") != "VACUUM (ANALYZE); CHECKPOINT" {
		t.Fatalf("statements: %q", got)
	}
}
