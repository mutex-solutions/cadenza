//go:build !keyhelpertrial

package main

import (
	"os"
	"runtime"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/adminfacts"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/control"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/grant"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/lifecycle"
	"github.com/mutex-solutions/cadenza/internal/pkg/safedial"
)

// thisSystem is the computer the helper is installed on. Nothing in the
// environment or the arguments leads it anywhere else.
func thisSystem() system {
	places, _ := keyhelper.PlacesOn(runtime.GOOS) // the parts refuse a system without any
	return system{state: places.State, self: os.Geteuid(), allowed: lifecycle.Allowed, listener: control.Listener,
		facts: adminfacts.Check, dial: safedial.Dialer(safedial.Options{}), clock: grant.NewClock()}
}
