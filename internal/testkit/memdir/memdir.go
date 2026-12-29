// Package memdir keeps the files of a test binary in memory where the system
// can: for tests that ask whether something works, when one write to a busy
// disk can take longer than a call may.
package memdir

import (
	"os"
	"testing"
)

// Main runs the tests with a folder of their own, in which t.TempDir makes its
// folders too, and returns their exit code. use gets the folder first.
func Main(m *testing.M, use func(dir string)) int {
	dir, err := os.MkdirTemp(inMemory(), "cadenza-test-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	for _, name := range []string{"TMPDIR", "GOTMPDIR"} { // where t.TempDir makes its folders
		if err := os.Setenv(name, dir); err != nil {
			panic(err)
		}
	}
	use(dir)
	return m.Run()
}
