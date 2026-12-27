package keyhelper

import (
	"strings"
	"testing"
)

func TestPlaces(t *testing.T) {
	for system, socket := range map[string]string{
		"linux": "/run/cadenza-keyhelper/control.sock", "darwin": "/var/run/cadenza-keyhelper/control.sock",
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
