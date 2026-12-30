package launch

import (
	"os"
	"strings"
)

// self is this program, also after an upgrade put another one in its place.
func self() (string, error) {
	const own = "/proc/self/exe"
	if _, err := os.Stat(own); err == nil {
		return own, nil
	}
	return os.Executable()
}

// realOwners reports whether user 0 is the system's owner here. In a sandbox
// with users of its own, anyone can be user 0 over folders of their own making.
func realOwners() bool {
	b, err := os.ReadFile("/proc/self/uid_map")
	return err == nil && strings.Join(strings.Fields(string(b)), " ") == "0 0 4294967295"
}
