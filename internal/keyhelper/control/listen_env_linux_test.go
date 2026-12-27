package control

import (
	"os"
	"testing"
)

// What told of the handed-over socket is gone once the helper looked at it,
// also when it was meant for another process.
func TestListenNamesLeaveTheEnvironment(t *testing.T) {
	names := []string{"LISTEN_PID", "LISTEN_FDS", "LISTEN_FDNAMES", "LISTEN_PIDFDID"}
	for _, name := range names {
		t.Setenv(name, "1") // process 1 is never this test
	}
	if _, err := handedOver(); err == nil {
		t.Fatal("a socket meant for another process was taken")
	}
	for _, name := range names {
		if _, there := os.LookupEnv(name); there {
			t.Errorf("still set: %s", name)
		}
	}
}
