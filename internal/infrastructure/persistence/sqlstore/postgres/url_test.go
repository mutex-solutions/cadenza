package postgres

import (
	"strings"
	"testing"
)

// No way to open the database repeats a word of a password that was typed
// wrong, and each says what to look at. Nothing listens on port 1.
func TestAWrongAddressIsNeverRepeated(t *testing.T) {
	for url, says := range map[string]string{ //nolint:gosec // made-up passwords
		"postgres://cadenza:TOP%SECRET@127.0.0.1:1/cadenza":                      "not a valid address",
		"postgres://cadenza:TOP/SECRET@127.0.0.1:1/cadenza":                      "the port is not a number",
		"postgres://cadenza:12/SECRET@127.0.0.1:1/cadenza":                       "@ in the wrong place",
		"postgres://cadenza:TOP@SECRET@127.0.0.1:1/cadenza":                      "@ in the wrong place",
		"postgres://cadenza SECRET@127.0.0.1:1/cadenza":                          "not a valid address",
		"postgres://cadenza:SECRET 127.0.0.1:1/cadenza":                          "not a valid address",
		"postgres://cadenza:SECRET@127.0.0.1:x1/cadenza":                         "the port is not a number",
		"postgres://cadenza:SECRET@127.0.0.1:1/cadenza?sslmode=SECRET":           "a TLS setting is wrong",
		"postgres://cadenza:SECRET@127.0.0.1:1/cadenza?sslrootcert=/SECRET/none": "can't be read (no such file",
		"postgres://cadenza:SECRET@127.0.0.1:1/cadenza?connect_timeout=SECRET":   "a setting after the ?",
		"postgres://cadenza:SECRET@127.0.0.1:1/cadenza?sslmode=disable":          "127.0.0.1:1",
	} {
		_, open := Open(t.Context(), url)
		_, _, _, snapshot := Snapshot(t.Context(), url, t.TempDir())
		for how, err := range map[string]error{"open": open, "snapshot": snapshot} {
			if err == nil {
				t.Fatalf("%s: %s opened", how, url)
			}
			if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "TOP") {
				t.Errorf("%s: the password of %s is in the error: %v", how, url, err)
			}
			if !strings.Contains(err.Error(), says) {
				t.Errorf("%s: %s: %v, want it to say %q", how, url, err, says)
			}
		}
	}
}

// What works today is still read as before.
func TestUnusualAddressesAreStillRead(t *testing.T) {
	for _, url := range []string{
		"postgres://u:p%40ss@db:5432/my@db", "postgres://u:p@one:5432,two:5433/cadenza", "postgres:///cadenza?host=/run/my@sockets",
		"postgresql://u:a:b@db/cadenza",
	} {
		if _, err := parseURL(url); err != nil {
			t.Errorf("%s: %v", url, err)
		}
	}
}
