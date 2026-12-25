package app

import (
	"bytes"
	"path/filepath"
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

func TestBannerNamesTheFullDataFolder(t *testing.T) {
	const warning = "from another one it begins as a new, empty server"
	print := func(c Config) string {
		var b bytes.Buffer
		c.Addr, c.PublicURL = "127.0.0.1:28793", "http://localhost:28793"
		PrintAddresses(&b, c, "", true)
		return b.String()
	}
	full, err := filepath.Abs("data")
	if err != nil {
		t.Fatal(err)
	}
	if got := print(Config{DataDir: "./data"}); !strings.Contains(got, "Data folder: "+full+"\n") || !strings.Contains(got, warning) {
		t.Errorf("a relative data folder:\n%s", got)
	}
	if got := print(Config{DataDir: full}); !strings.Contains(got, "Data folder: "+full+"\n") || strings.Contains(got, warning) {
		t.Errorf("a full data folder:\n%s", got)
	}
	inside := Config{DataDir: "/data"}
	inside.InContainer()
	if got := print(inside); strings.Contains(got, "Data folder") {
		t.Errorf("a container's own path helps nobody outside it:\n%s", got)
	}
}
