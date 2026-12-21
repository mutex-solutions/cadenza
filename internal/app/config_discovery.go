package app

import (
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// parseDiscovery reads CADENZA_DISCOVERY. set is false when the variable is
// unset: LAN discovery then follows the server mode (on in Local, off in
// Public). The discovery package itself never reads the environment; this
// setting reaches it through infrastructure.Settings.
func parseDiscovery(v string) (set, on bool, err error) { return parseOnOff("CADENZA_DISCOVERY", v) }

func (c Config) discoveryStatus(hasLAN bool, port string) *spec.Discovery {
	switch {
	case !c.Discovery && c.discoverySet:
		return &spec.Discovery{Reason: "CADENZA_DISCOVERY is set to off."}
	case !c.Discovery:
		return &spec.Discovery{Reason: "The server started in Public mode. Set CADENZA_DISCOVERY=on to turn it on."}
	case discovery.IsLoopbackListen(c.Addr):
		return &spec.Discovery{Reason: "Only this computer can reach the server. To allow phones on your network, set CADENZA_ADDR=:" + port + "."}
	case !hasLAN:
		return &spec.Discovery{Reason: "The server has no local network address."}
	default:
		return &spec.Discovery{On: true}
	}
}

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
