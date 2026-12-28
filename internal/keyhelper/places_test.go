package keyhelper

import (
	"strings"
	"testing"
)

// A Mac empties /var/run when it starts, and launchd makes no folder for a
// socket. What stood there would be gone for good after the first restart.
func TestAMacKeepsTheHelpersPlaces(t *testing.T) {
	p, _ := PlacesOn("darwin")
	for _, at := range []string{p.State, p.Allowed, p.Socket, p.Asked, p.Answered} {
		for _, emptied := range []string{"/var/run/", "/private/var/run/", "/tmp/", "/private/tmp/"} {
			if strings.HasPrefix(at, emptied) {
				t.Errorf("%s is gone after a restart", at)
			}
		}
	}
	// The helper's account owns State and could swap what lies in it.
	if strings.HasPrefix(p.Socket, p.State+"/") {
		t.Errorf("%s lies in the helper's own folder", p.Socket)
	}
}

func TestPlaces(t *testing.T) {
	for system, socket := range map[string]string{
		"linux": "/run/cadenza-keyhelper/control.sock", "darwin": "/var/db/cadenza-keyhelper-run/control.sock",
	} {
		p, ok := PlacesOn(system)
		if !ok || p.Socket != socket {
			t.Errorf("%s: %+v", system, p)
		}
		seen := map[string]bool{}
		for _, at := range []string{p.State, p.Allowed, p.Socket, p.Asked, p.Answered} {
			if !strings.HasPrefix(at, "/") || seen[at] {
				t.Errorf("%s: %q is no place of its own", system, at)
			}
			seen[at] = true
		}
		if p.Service == "" || p.RecheckUnit == "" {
			t.Errorf("%s: a service has no name: %+v", system, p)
		}
	}
	if _, ok := PlacesOn("windows"); ok {
		t.Error("the helper has places on a system it doesn't run on")
	}
}
