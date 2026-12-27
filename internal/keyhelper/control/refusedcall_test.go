package control

import (
	"slices"
	"testing"
)

// Go tries bind by itself before its first look-up of a name, to learn what the
// system can do. The service's filter refuses that call: without an error to
// answer with, systemd's filter ends the helper there, at its first call out.
func TestARefusedCallDoesNotEndTheHelper(t *testing.T) {
	if !slices.Contains(settings(t, places(t, "linux").Service), "SystemCallErrorNumber=EPERM") {
		t.Error("a refused system call ends the helper: no line SystemCallErrorNumber=EPERM")
	}
}
