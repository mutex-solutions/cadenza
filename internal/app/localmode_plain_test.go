package app

import "testing"

func TestPlainHTTPWarnsOnlyForPublicAddresses(t *testing.T) {
	for url, want := range map[string]bool{
		"http://203.0.113.7:24680": true, "http://cadenza.example.com": true, "https://cadenza.example.com": false,
		"http://192.168.1.20:24680": false, "http://localhost:24680": false, "http://box.tail1.ts.net": false,
	} {
		if got := (&Config{PublicURL: url}).plainHTTP(); got != want {
			t.Errorf("plainHTTP(%s) = %v, want %v", url, got, want)
		}
	}
}
