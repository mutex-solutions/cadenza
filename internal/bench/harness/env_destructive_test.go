package harness

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
)

// The benchmark refuses to wipe Postgres without an explicit destructive
// opt-in, and refuses system databases even with it.
func TestPostgresWipeRequiresOptInAndDisposableDatabase(t *testing.T) {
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
	if _, err := disposableDatabase("postgres://localhost:5432/"); err == nil {
		t.Fatal("a URL with no database name was accepted")
	}
	for _, name := range []string{"postgres", "template0", "template1"} {
		if _, err := disposableDatabase("postgres://localhost:5432/" + name); err == nil {
			t.Errorf("system database %s accepted", name)
		}
	}
	if name, err := disposableDatabase(url); err != nil || name != "cadenza_bench" {
		t.Fatalf("disposable database: %q %v", name, err)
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
