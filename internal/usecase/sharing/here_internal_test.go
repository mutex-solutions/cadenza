package sharing

import "testing"

// The share host that is this server is named after its address, and the
// hosted service by its name: never "This server".
func TestHostNameIsTheAddressOrCadenzaHosted(t *testing.T) {
	for url, want := range map[string]string{
		"https://cadenza.mutex.solutions":  "Cadenza Hosted",
		"https://cadenza.mutex.solutions/": "Cadenza Hosted",
		"https://cadenza.acme.com":         "cadenza.acme.com",
		"http://192.168.1.20:8080":         "192.168.1.20:8080",
	} {
		if got := hostName(url); got != want {
			t.Errorf("hostName(%q) = %q, want %q", url, got, want)
		}
	}
}
