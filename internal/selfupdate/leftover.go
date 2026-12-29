package selfupdate

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// newFilePart stands between the program's name and the numbers in the name
// of a new binary that is not in place yet: .cadenza-new-<process>-<number>.
// Releases up to v0.3.23 wrote only the last number.
const newFilePart = "-new-"

// newFileNumbers matches decimal numbers without leading zeros, as an upgrade
// writes them.
var newFileNumbers = regexp.MustCompile(`^(?:([1-9][0-9]*)-)?(0|[1-9][0-9]*)$`)

// quietTime is longer than an upgrade leaves its new binary untouched: it
// writes without a pause, then runs the binary for at most 30 seconds.
const quietTime = time.Minute

// RemoveLeftovers deletes the new binaries that upgrades of exe left beside
// it when they were stopped before the swap. A file goes only when its whole
// name is one an upgrade gives, it is a plain file of this user, and the
// process it names has surely ended. Only a name without a process goes by
// time: once nothing touched the file for quietTime. In doubt a file stays,
// as does one that can't be deleted: it never stops an upgrade. install.sh
// and install-server.sh have the same rule.
func RemoveLeftovers(exe string) {
	dir, prefix := filepath.Dir(exe), "."+name(exe)+newFilePart
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.Name(), prefix)
		if !ok {
			continue
		}
		process, ok := newFileProcess(rest)
		if !ok {
			continue
		}
		path := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || !ownFile(path, info) {
			continue
		}
		if process == 0 && time.Since(info.ModTime()) > quietTime || process != 0 && processEnded(process) {
			_ = os.Remove(path)
		}
	}
}

// newFileProcess reads what follows newFilePart in a file's name: the process
// that wrote the file, 0 when the name has none, and whether an upgrade can
// have written this at all. os.CreateTemp ends a name with a 32-bit number.
func newFileProcess(rest string) (process int, ok bool) {
	numbers := newFileNumbers.FindStringSubmatch(rest)
	if numbers == nil {
		return 0, false
	}
	if _, err := strconv.ParseUint(numbers[2], 10, 32); err != nil {
		return 0, false
	}
	if numbers[1] == "" {
		return 0, true
	}
	pid, err := strconv.ParseInt(numbers[1], 10, 32)
	return int(pid), err == nil
}
