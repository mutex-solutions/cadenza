package app

import (
	"bytes"
	"strings"
	"testing"
)

func TestBannerShowsTheSetupTokenUntilSetup(t *testing.T) {
	c := Config{Addr: "127.0.0.1:28793", PublicURL: "http://localhost:28793"}
	var b bytes.Buffer
	PrintAddresses(&b, c, "cz_setup_abc", true)
	if !strings.Contains(b.String(), "cz_setup_abc") || !strings.Contains(b.String(), "http://localhost:28793") {
		t.Fatalf("banner:\n%s", b.String())
	}
	b.Reset()
	PrintAddresses(&b, c, "", true)
	if strings.Contains(b.String(), "setup token") {
		t.Fatalf("a set-up server must not mention a token:\n%s", b.String())
	}
}
