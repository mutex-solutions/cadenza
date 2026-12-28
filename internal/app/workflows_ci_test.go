package app

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// CI and `make test-postgres` run the packages that open Postgres, but not
// the slow SQLite store tests already covered by "Go test -race".
func TestPostgresTestsRunWhatOpensPostgres(t *testing.T) {
	want := postgresPackages(t)
	makefile, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"ci.yml postgres":        workflowJobs(t, "ci.yml")["postgres"],
		"Makefile test-postgres": regexp.MustCompile(`(?m)^test-postgres:(?:\n\t.*)+`).FindString(string(makefile)),
	} {
		requireAll(t, name, text, "CADENZA_TEST_POSTGRES", "TestSharedReadsBatchTheirQueriesPostgres")
		var got []string
		for _, arg := range regexp.MustCompile(` \./(internal/\S+)`).FindAllStringSubmatch(text, -1) {
			got = append(got, testedPackages(t, arg[1])...)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s runs\n%s\nwant the packages whose tests read CADENZA_TEST_POSTGRES:\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// The browser tests' shards take about as long as each other: a weight for each, as the slow tests are not spread evenly.
func TestBrowserShardsAreWeighed(t *testing.T) {
	job := workflowJobs(t, "ci.yml")["web-e2e"]
	shards := regexp.MustCompile(`shard: \[([\d, ]+)\]`).FindStringSubmatch(job)
	weights := regexp.MustCompile(`PWTEST_SHARD_WEIGHTS: "([\d:]+)"`).FindStringSubmatch(job)
	if shards == nil || weights == nil {
		t.Fatalf("ci.yml web-e2e: shards %q, weights %q", shards, weights)
	}
	if n, w := strings.Count(shards[1], ",")+1, strings.Count(weights[1], ":")+1; n != w {
		t.Errorf("ci.yml web-e2e: %d shards and %d weights", n, w)
	}
}

// The size check runs for whatever ends up in the web app's files. The licences page shows THIRD_PARTY_LICENSES, which
// a new Go module changes without touching client/.
func TestBundleSizeRunsForAllTheWebAppIsMadeOf(t *testing.T) {
	text := readWorkflow(t, "bundle-size.yml")
	for _, event := range []string{"pull_request", "push"} {
		block := regexp.MustCompile(`(?m)^  ` + event + `:\n(?:    .*\n)+`).FindString(text)
		paths := regexp.MustCompile(`(?m)^    paths: \[(.*)\]$`).FindStringSubmatch(block)
		if paths == nil {
			t.Errorf("bundle-size.yml %s: no paths in %q", event, block)
			continue
		}
		requireAll(t, "bundle-size.yml "+event, paths[1], `"client/**"`, `"THIRD_PARTY_LICENSES"`)
	}
}

// postgresPackages are the storage and benchmark packages, and this one, whose tests read CADENZA_TEST_POSTGRES.
func postgresPackages(t *testing.T) []string {
	t.Helper()
	var out []string
	dirs := slices.Concat(testedPackages(t, "internal/app"), testedPackages(t, "internal/infrastructure/..."), testedPackages(t, "internal/bench/..."))
	slices.Sort(dirs)
	for _, dir := range dirs {
		files, err := filepath.Glob("../../" + dir + "/*_test.go")
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(files, func(f string) bool {
			body, err := os.ReadFile(f)
			return err == nil && strings.Contains(string(body), "CADENZA_TEST_POSTGRES")
		}) {
			out = append(out, dir)
		}
	}
	return out
}

// testedPackages are the packages with tests that a go test argument names, sorted.
func testedPackages(t *testing.T, arg string) []string {
	t.Helper()
	root, below := strings.CutSuffix(arg, "/...")
	var out []string
	err := filepath.WalkDir("../../"+root, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		if files, _ := filepath.Glob(path + "/*_test.go"); len(files) > 0 {
			out = append(out, strings.TrimPrefix(filepath.ToSlash(path), "../../"))
		}
		if !below {
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
