package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Anything may answer at the server's address: what it calls its version is
// printed only when it is one.
func TestServerUpgradePrintsOnlyVersions(t *testing.T) {
	for says, want := range map[string]string{
		"0.2.11": "v0.2.11", "v0.3.20-3-gabcdef1": "v0.3.20-3-gabcdef1", "dev": "a development build",
		"0.3.0\x1b]0;hello\x07": "another version", "all is well\nrun this": "another version", "x-3-gabcdef1": "another version", "": "another version",
	} {
		answering := func(context.Context) (string, error) { return says, nil }
		if _, err := restarted(t, "linux", "0.2.10", answering); err == nil || !strings.Contains(err.Error(), "("+want+" answers instead)") || strings.ContainsAny(err.Error(), "\x1b\x07") {
			t.Errorf("%q after the restart: %v", says, err)
		}
		r := installedServer(t, newFakeRelease(t, "0.3.0"), "0.2.11")
		r.u.answering = answering
		r.u.sayRestart(t.Context(), "0.3.0", "server.sh")
		if out := r.out.String(); !strings.Contains(out, want+" still runs") || strings.ContainsAny(out, "\x1b\x07") {
			t.Errorf("%q without a restart: %q", says, out)
		}
	}
}

// A build from a commit after a release warns about that release and older
// ones as the release does.
func TestServerUpgradeFromABuildToAnOlderRelease(t *testing.T) {
	rel := newFakeRelease(t, "0.3.21", "0.3.20", "0.2.9")
	for want, older := range map[string]bool{"0.2.9": true, "0.3.20": true, "0.3.21": false} {
		for _, current := range []string{"0.3.20-3-gabcdef1", "0.3.20-3-gabcdef1-dirty"} {
			r := installedServer(t, rel, current)
			if err := runUpgrade(t.Context(), r.u, []string{"--check", "--version", want}); err != nil {
				t.Fatal(err)
			}
			out := r.out.String()
			if got := strings.Contains(out, "can be replaced with the older v"+want) && strings.Contains(out, "will not start on a database v"+current+" has already updated"); got != older {
				t.Errorf("from %s to %s says older %v, want %v:\n%s", current, want, got, older, out)
			}
		}
	}
	for _, current := range []string{"dev", "f8a38eb", ""} {
		if olderThan("0.2.9", current) {
			t.Errorf("v0.2.9 is called older than %q", current)
		}
	}
}

// Two versions with the same database: when the second doesn't start, the
// database isn't why.
func TestAFailedUpgradeWithTheSameDatabaseDoesNotBlameIt(t *testing.T) {
	mine, err := databaseSchemas()
	if err != nil {
		t.Fatal(err)
	}
	for schemas, blamed := range map[string]bool{mine: false, "sqlite 1 postgres 1": true} {
		for current, blame := range map[string]string{"0.3.0": "will not start on a database", "0.2.8": "still be updating the database"} {
			program := filepath.Join(t.TempDir(), "cadenza-server")
			if err := os.WriteFile(program, []byte("cadenza-server 0.2.9"), 0o600); err != nil {
				t.Fatal(err)
			}
			u := installedServer(t, newFakeRelease(t, "0.3.0", "0.2.9"), current).u
			u.schemas = func(context.Context, string) string { return schemas }
			same := false
			if _, err := u.sayingChanges(current, "0.2.9", &same)(t.Context(), program); err != nil {
				t.Fatal(err)
			}
			msg := u.notRunning(current, "0.2.9", same, errors.New("refused")).Error()
			if strings.Contains(msg, blame) != blamed || !strings.Contains(msg, "Its log says more") {
				t.Errorf("from %s with %q:\n%s", current, schemas, msg)
			}
		}
	}
}
