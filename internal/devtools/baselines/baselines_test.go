package baselines

import (
	"os"
	"reflect"
	"testing"
)

const golangci = `linters:
  exclusions:
    rules:
      - path: internal/cli/client\.go$
        linters: [gocyclo]
        text: 'of func ` + "`" + `(\(\*App\)\.do|cmdWait)` + "`" + ` is high'
      - path: internal/other\.go$
        linters: [errcheck]
        text: 'of func ` + "`" + `(notCyclo)` + "`" + ` is high'
`

func TestComplexityEntries(t *testing.T) {
	got, err := ComplexityEntries(golangci)
	if err != nil {
		t.Fatal(err)
	}
	want := Entries{`internal/cli/client\.go$ \(\*App\)\.do`: 0, `internal/cli/client\.go$ cmdWait`: 0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The real config must parse to its complexity baseline: if its layout
// changes, the shrink-only check must not silently see nothing.
func TestRepositoryConfigParses(t *testing.T) {
	raw, err := os.ReadFile("../../../.golangci.yml")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ComplexityEntries(string(raw))
	if err != nil || len(got) < 30 {
		t.Fatalf("found %d complexity entries (%v); the layout of .golangci.yml changed", len(got), err)
	}
}

func TestSizeAndLineEntries(t *testing.T) {
	got, err := SizeEntries("# c\ngenerated a.ts\nfile-lines b.go 600\nfunc-lines b.go F 90\n")
	if err != nil {
		t.Fatal(err)
	}
	want := Entries{"generated a.ts": 0, "file-lines b.go": 600, "func-lines b.go F": 90}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := SizeEntries("bogus\n"); err == nil {
		t.Error("want a parse error")
	}
	lines, _ := LineEntries("# comment\n**/dist\n\n apps/x.ts \n")
	if !reflect.DeepEqual(lines, Entries{"**/dist": 0, "apps/x.ts": 0}) {
		t.Errorf("lines = %v", lines)
	}
}

func TestKeyedEntries(t *testing.T) {
	got, err := KeyedEntries("# KB\nassets/chart.js 219\n\n viewer/viewer.js 12 \n")
	if err != nil {
		t.Fatal(err)
	}
	if want := (Entries{"assets/chart.js": 219, "viewer/viewer.js": 12}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, bad := range []string{"assets/chart.js\n", "a b 3\n", "a big\n"} {
		if _, err := KeyedEntries(bad); err == nil {
			t.Errorf("%q: want a parse error", bad)
		}
	}
}

// The real bundle baseline must parse, or the shrink-only check sees nothing.
func TestRepositoryBundleBaselineParses(t *testing.T) {
	raw, err := os.ReadFile("../../../client/size-baseline.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := KeyedEntries(string(raw)); err != nil {
		t.Fatal(err)
	}
}

func TestGrown(t *testing.T) {
	before := Entries{"file-lines a.go": 600, "file-lines b.go": 700, "x": 0}
	cases := []struct {
		name string
		now  Entries
		want []string
	}{
		{"unchanged", Entries{"file-lines a.go": 600, "file-lines b.go": 700, "x": 0}, nil},
		{"removed and lowered are fine", Entries{"file-lines a.go": 550}, nil},
		{"raised fails", Entries{"file-lines a.go": 601}, []string{"raised from 600 to 601: file-lines a.go"}},
		{"added fails", Entries{"x": 0, "y": 0}, []string{"added: y"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Grown(before, c.now); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestRenamedFollowsMovedFiles(t *testing.T) {
	before := Entries{
		"func-lines internal/review/agent.go Service.Ask": 97,
		`internal/review/agent\.go$ \(\*Service\)\.Ask`:   0,
		"file-lines internal/other.go":                    600,
	}
	got := before.Renamed(map[string]string{"internal/review/agent.go": "internal/usecase/library/agent.go"})
	want := Entries{
		"func-lines internal/usecase/library/agent.go Service.Ask": 97,
		`internal/usecase/library/agent\.go$ \(\*Service\)\.Ask`:   0,
		"file-lines internal/other.go":                             600,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if !reflect.DeepEqual(before.Renamed(nil), before) {
		t.Error("no renames must leave the entries as they are")
	}
}
