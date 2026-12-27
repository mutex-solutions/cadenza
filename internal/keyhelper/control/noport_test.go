package control

import (
	"slices"
	"testing"
)

// systemd passes over SocketBindDeny= without a word to the service where the
// library libbpf is missing, as on a plain Debian. The filter needs no library.
func TestNoPortAlsoWithoutLibbpf(t *testing.T) {
	unit := settings(t, places(t, "linux").Service)
	allowed := slices.Index(unit, "SystemCallFilter=@system-service")
	for _, line := range []string{"SystemCallFilter=~bind listen", "SystemCallFilter=~io_uring_setup"} {
		if refused := slices.Index(unit, line); refused < 0 || refused < allowed {
			t.Errorf("without libbpf the service can listen on a network port: no line %s after the allowed calls", line)
		}
	}
}
