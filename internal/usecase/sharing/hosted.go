package sharing

import (
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Cadenza Hosted, and the operator's switch that keeps this server away from it.

// HostedHost is where Cadenza Hosted answers.
const HostedHost = "cadenza.mutex.solutions"

// isHosted reports whether an address is Cadenza Hosted's, with or without a
// scheme, port or path.
func isHosted(addr string) bool {
	addr = strings.TrimSpace(addr)
	if !strings.Contains(addr, "://") {
		addr = "https://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSuffix(u.Hostname(), "."), HostedHost)
}

// checkHosted refuses Cadenza Hosted when the operator turned it off. Taking
// a copy down is never refused: what was sent before stays removable.
func (s *Service) checkHosted(addr string) error {
	if !s.d.HostedOff || !isHosted(addr) || s.isHere(addr) {
		return nil
	}
	return kernel.Forbidden("Cadenza Hosted is turned off on this server").
		WithFix("connect another Public source, or ask who runs this server to remove CADENZA_HOSTED=off")
}
