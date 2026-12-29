package shard

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSplitBalancesByWeight(t *testing.T) {
	w := Weights{"cli": 150, "prepare": 120, "e2e": 100, "review": 30}
	pkgs := []string{"a", "b", "cli", "e2e", "prepare", "review"}
	got := Split(pkgs, w, 3)
	want := [][]string{{"cli"}, {"a", "b", "prepare"}, {"e2e", "review"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Split = %v, want %v", got, want)
	}
}

func TestSplitCoversEveryPackageOnce(t *testing.T) {
	pkgs := []string{"p1", "p2", "p3", "p4", "p5", "p6", "p7"}
	seen := map[string]int{}
	for _, s := range Split(pkgs, Weights{"p3": 9}, 4) {
		for _, p := range s {
			seen[p]++
		}
	}
	for _, p := range pkgs {
		if seen[p] != 1 {
			t.Errorf("%s is in %d shards", p, seen[p])
		}
	}
}

func TestSplitIsStableAndHandlesEdges(t *testing.T) {
	pkgs := []string{"z", "y", "x"}
	if a, b := Split(pkgs, nil, 2), Split([]string{"x", "z", "y"}, nil, 2); !reflect.DeepEqual(a, b) {
		t.Fatalf("order of input changed the split: %v vs %v", a, b)
	}
	if got := Split(pkgs, nil, 0); !reflect.DeepEqual(got, [][]string{{"x", "y", "z"}}) {
		t.Fatalf("n=0: %v", got)
	}
	if got := Split([]string{"a"}, nil, 3); len(got) != 3 || len(got[1]) != 0 || len(got[2]) != 0 {
		t.Fatalf("more shards than packages: %v", got)
	}
}

func TestParseWeights(t *testing.T) {
	w, err := ParseWeights(strings.NewReader("# comment\n\nexample.com/a 12.5\nexample.com/b 3\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w, Weights{"example.com/a": 12.5, "example.com/b": 3}) {
		t.Fatalf("got %v", w)
	}
	for _, bad := range []string{"a\n", "a b\n", "a -1\n", "a 1 2\n"} {
		if _, err := ParseWeights(strings.NewReader(bad)); err == nil {
			t.Errorf("ParseWeights(%q): want an error", bad)
		}
	}
}

// The repository's weights file must parse: CI reads it on every run.
func TestRepositoryWeightsParse(t *testing.T) {
	raw, err := os.ReadFile("../../../scripts/test-weights.txt")
	if err != nil {
		t.Fatal(err)
	}
	w, err := ParseWeights(strings.NewReader(string(raw)))
	if err != nil || len(w) == 0 {
		t.Fatalf("scripts/test-weights.txt: %d weights, %v", len(w), err)
	}
	// A package that moved would count as one second, and its shard would take far longer than the others.
	for pkg := range w {
		dir, ok := strings.CutPrefix(pkg, "github.com/mutex-solutions/cadenza/")
		if files, _ := filepath.Glob("../../../" + dir + "/*_test.go"); !ok || len(files) == 0 {
			t.Errorf("scripts/test-weights.txt: %s has no tests", pkg)
		}
	}
}

// The slowest packages weigh what they take, in seconds with some room: with the weights they had when they were small,
// one shard took three times as long as another.
func TestTheSlowestPackagesAreWeighed(t *testing.T) {
	raw, err := os.ReadFile("../../../scripts/test-weights.txt")
	if err != nil {
		t.Fatal(err)
	}
	w, err := ParseWeights(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for pkg, least := range map[string]float64{
		"internal/adapters/httpapi": 300, "internal/bench/harness": 200, "internal/bench/selftest": 120, "internal/app": 180, "internal/infrastructure/backup": 150,
		"internal/infrastructure/persistence/sqlstore/sqlite": 150, "internal/infrastructure/persistence/sqlstore": 150,
	} {
		if got := w["github.com/mutex-solutions/cadenza/"+pkg]; got < least {
			t.Errorf("scripts/test-weights.txt: %s weighs %v, want at least %v", pkg, got, least)
		}
	}
}
