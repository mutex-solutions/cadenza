package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// "Updates the database" is said only of a version that does.
func TestServerUpgradeSaysWhatHappensToTheDatabase(t *testing.T) {
	mine, err := databaseSchemas()
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		schemas    string
		want, lack string
	}{
		"the same schemas":               {mine, "v0.3.0 makes no database changes since v0.2.11.", "Back it up"},
		"others":                         {"sqlite 9999 postgres 9999", "v0.3.0 updates the database when it starts. Back it up", "no database changes"},
		"a version that does not say it": {"", "v0.3.0 may update the database when it starts. Back it up", "no database changes"},
	} {
		t.Run(name, func(t *testing.T) {
			r := installedServer(t, newFakeRelease(t, "0.3.0"), "0.2.11")
			r.u.schemas = func(context.Context, string) string { return c.schemas }
			if err := runUpgrade(t.Context(), r.u, nil); err != nil {
				t.Fatal(err)
			}
			if out := r.out.String(); strings.Count(out, c.want) != 1 || strings.Contains(out, c.lack) {
				t.Errorf("want %q once and no %q:\n%s", c.want, c.lack, out)
			}
			r = installedServer(t, newFakeRelease(t, "0.3.0"), "0.2.11")
			if err := runUpgrade(t.Context(), r.u, []string{"--check"}); err != nil || !strings.Contains(r.out.String(), "v0.3.0 may update the database") {
				t.Errorf("--check can't know it: %v\n%s", err, r.out)
			}
		})
	}
}

// An older version doesn't update the database, and is never said to, whether
// or not it tells its schemas.
func TestServerUpgradeToAnOlderVersionSaysOnlyWhatIsTrue(t *testing.T) {
	rel := newFakeRelease(t, "0.3.0", "0.2.9")
	const refuses = "v0.2.9 is older than v0.3.0: it will not start on a database v0.3.0 has already updated; restore a backup v0.2.9 made instead"
	for name, c := range map[string]struct {
		schemas, want string
		docker        bool
		args          []string
	}{
		"others":          {schemas: "sqlite 1 postgres 1", want: refuses},
		"does not say it": {want: refuses},
		"only asked":      {want: refuses, args: []string{"--check"}},
		"in a container":  {want: refuses, docker: true, args: []string{"--check"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := installedServer(t, rel, "0.3.0")
			r.u.schemas = func(context.Context, string) string { return c.schemas }
			r.u.inDocker = c.docker
			if err := runUpgrade(t.Context(), r.u, append([]string{"--version", "0.2.9"}, c.args...)); err != nil {
				t.Fatal(err)
			}
			if out := r.out.String(); strings.Count(out, c.want) != 1 || strings.Contains(out, "the database when it starts") || strings.Contains(out, "updated to") {
				t.Errorf("want %q once, and nothing about an update:\n%s", c.want, out)
			}
		})
	}
	_, err := restarted(t, "linux", "0.4.0", func(context.Context) (string, error) { return "", errors.New("refused") })
	if msg := err.Error(); strings.Contains(msg, "still be updating") || !strings.Contains(msg, "v0.3.0 is older than v0.4.0: it will not start") {
		t.Error(msg)
	}
}

// Releases from before it print their version, which is no answer.
func TestBinarySchemas(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "cadenza-server")
	for says, want := range map[string]string{"sqlite 76 postgres 75": "sqlite 76 postgres 75", "cadenza-server 0.3.15": ""} {
		if err := os.WriteFile(exe, []byte("#!/bin/sh\n[ \"$*\" = 'version --schema' ] && echo '"+says+"'\n"), 0o700); err != nil { //nolint:gosec // a fake program
			t.Fatal(err)
		}
		if got := binarySchemas(t.Context(), exe); got != want {
			t.Errorf("%q gives %q, want %q", says, got, want)
		}
	}
	if mine, err := databaseSchemas(); err != nil || !schemaLine.MatchString(mine) {
		t.Errorf("this program says %q, %v", mine, err)
	}
	if err := run([]string{"version", "--schema"}); err != nil {
		t.Error(err)
	}
}
