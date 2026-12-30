package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// parseDiscovery reads CADENZA_DISCOVERY. set is false when the variable is
// unset: LAN discovery then follows the server mode (on in Local, off in
// Public). The discovery package itself never reads the environment; this
// setting reaches it through infrastructure.Settings.
func parseDiscovery(v string) (set, on bool, err error) { return parseOnOff("CADENZA_DISCOVERY", v) }

// Why LAN discovery is off in a container: with an address phones can use,
// and without one.
const (
	containerReason          = "The server runs in a container, where phones can't find it by themselves: add it with the QR code or by typing its address."
	containerNoAddressReason = "The server runs in a container, where phones can't find it by themselves. " +
		"On your phone, type this computer's network address and the container's published port under Add a source. " +
		"For a QR code, set CADENZA_PUBLIC_URL to that address, or open the web app at it instead of localhost."
)

func (c Config) discoveryStatus(hasLAN bool, port string) *spec.Discovery {
	switch {
	case !c.Discovery && c.discoverySet:
		return &spec.Discovery{Reason: "CADENZA_DISCOVERY is set to off."}
	case !c.Discovery && c.container && c.Local():
		return &spec.Discovery{Reason: containerReason}
	case !c.Discovery:
		return &spec.Discovery{Reason: "The server started in Public mode. Set CADENZA_DISCOVERY=on to turn it on."}
	case discovery.IsLoopbackListen(c.Addr):
		if c.tailscaleServe() {
			return &spec.Discovery{Reason: "With Tailscale Serve, use the HTTPS address on your tailnet."}
		}
		return &spec.Discovery{Reason: "Only this computer can reach the server. To allow phones on your network, set CADENZA_ADDR=:" + port + "."}
	case !hasLAN:
		return &spec.Discovery{Reason: "The server has no local network address."}
	default:
		return &spec.Discovery{On: true}
	}
}

// SwitchWords lists the spellings read by parseOnOff, starting with the usual one.
func SwitchWords(on bool) []string {
	if on {
		return []string{"on", "true", "yes", "1"}
	}
	return []string{"off", "false", "no", "0"}
}

// parseOnOff reads an on/off setting in the words people use for it; set is
// false when it is empty. Any other word is an error that names them.
func parseOnOff(name, v string) (set, on bool, err error) {
	v = strings.ToLower(strings.TrimSpace(v))
	switch {
	case v == "":
		return false, false, nil
	case slices.Contains(SwitchWords(true), v):
		return true, true, nil
	case slices.Contains(SwitchWords(false), v):
		return true, false, nil
	default:
		return false, false, fmt.Errorf("%s must be on or off (true, yes, 1 and false, no, 0 are read too)", name)
	}
}

// switchedOff reads an on/off setting that is on unless it says off.
func switchedOff(name, v string) (bool, error) {
	set, on, err := parseOnOff(name, v)
	return set && !on, err
}

// followStoredMode turns the discovery default off when the stored mode is
// Public. That mode is known only after the account service loads. The
// setting stays for the banner and for later Local mode requests.
func (p *parts) followStoredMode() {
	if !p.Config.Discovery || p.Config.discoverySet || !p.Services.Accounts.Public() {
		return
	}
	p.Config.Discovery = false
	p.Discovery = nil
	p.API.SetAddresses(p.Config.versionAddresses(listenIPs, time.Now))
}
