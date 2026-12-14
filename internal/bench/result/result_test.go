package result

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

func TestWriteThenRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "run.json")
	in := Run{Schema: Schema, Tier: "quick", Engines: []Engine{{Name: "sqlite",
		Actions: []Action{{Name: "library", Latency: stats.Summary{N: 3, P99: 4.5}}}}}}
	if err := Write(p, in); err != nil {
		t.Fatal(err)
	}
	out, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	a, ok := out.Engines[0].Find("library")
	if !ok || a.Latency.P99 != 4.5 || out.Tier != "quick" {
		t.Fatalf("read back %+v", out)
	}
	if _, ok := out.Engines[0].Find("nope"); ok {
		t.Fatal("found a missing action")
	}
}

func TestReadRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(bad); err == nil {
		t.Fatal("broken JSON accepted")
	}
	old := filepath.Join(dir, "old.json")
	if err := os.WriteFile(old, []byte(`{"schema":0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(old); err == nil || !strings.Contains(err.Error(), "format 0") {
		t.Fatalf("old format: %v", err)
	}
	if _, err := Read(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("missing file accepted")
	}
}

func TestGrew(t *testing.T) {
	if (Growth{Small: 3, Large: 3}).Grew() || !(Growth{Small: 3, Large: 3.5}).Grew() || (Growth{Small: 4, Large: 3}).Grew() {
		t.Fatal("Grew wrong")
	}
}
