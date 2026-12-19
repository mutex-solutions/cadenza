package app

import (
	"fmt"
	"strings"
)

// parseDiscovery reads CADENZA_DISCOVERY. set is false when the variable is
// unset: LAN discovery then follows the server mode (on in Local, off in
// Public). The discovery package itself never reads the environment; this
// setting reaches it through infrastructure.Settings.
func parseDiscovery(v string) (set, on bool, err error) { return parseOnOff("CADENZA_DISCOVERY", v) }

// parseOnOff reads an on/off setting; set is false when it is empty.
func parseOnOff(name, v string) (set, on bool, err error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "":
		return false, false, nil
	case "on":
		return true, true, nil
	case "off":
		return true, false, nil
	default:
		return false, false, fmt.Errorf("%s must be on or off", name)
	}
}
