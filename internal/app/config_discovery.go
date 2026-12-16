package app

import (
	"fmt"
	"strings"
)

// parseDiscovery reads CADENZA_DISCOVERY: unset or on turns LAN discovery on,
// off turns it off. The discovery package itself never reads the environment;
// this setting reaches it through infrastructure.Settings.
func parseDiscovery(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "on":
		return true, nil
	case "off":
		return false, nil
	default:
		return false, fmt.Errorf("CADENZA_DISCOVERY must be on or off")
	}
}
