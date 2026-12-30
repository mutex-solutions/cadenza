//go:build unix

package cli

import (
	"os"
	"testing"
)

// onlyMine fails unless nobody but this user can read the file at path.
func onlyMine(t *testing.T, path string) {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("%s has mode %v", path, st.Mode())
	}
}
