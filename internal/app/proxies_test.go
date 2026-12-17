package app

import (
	"os"
	"strings"
	"testing"
)

func TestDeployShapesTrustTheirProxy(t *testing.T) {
	files := map[string]string{
		"../../deploy/hosted/cadenza.env.example": "CADENZA_TRUSTED_PROXIES=172.30.0.2/32",
		"../../deploy/hosted/compose.yml":         "ipv4_address: 172.30.0.2",
		"../../deploy/local-hosted/compose.yml":   "CADENZA_TRUSTED_PROXIES: 172.30.1.2/32",
		"../../deploy/hosted/fly.toml":            `CADENZA_TRUSTED_PROXIES = "172.16.0.0/12"`,
	}
	for path, want := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), want) {
			t.Errorf("%s must contain %q so clients are not all the proxy", path, want)
		}
	}
}

// A managed-Postgres deployment must configure without POSTGRES_PASSWORD;
// only the optional compose.db.yml layer requires it.
func TestHostedManagedDBComposeNeedsNoPostgresPassword(t *testing.T) {
	base, err := os.ReadFile("../../deploy/hosted/compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(base), "POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?") {
		t.Fatal("compose.yml requires POSTGRES_PASSWORD even when the db profile is off")
	}
	override, err := os.ReadFile("../../deploy/hosted/compose.db.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(override), "POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?") {
		t.Fatal("compose.db.yml must require POSTGRES_PASSWORD when used")
	}
}

func TestTrustedProxiesConfig(t *testing.T) {
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == "CADENZA_TRUSTED_PROXIES" {
				return v
			}
			return ""
		}
	}
	c, err := LoadConfig(env(""))
	if err != nil || len(c.TrustedProxies) != 0 {
		t.Fatalf("default trusts nobody: %v %v", c.TrustedProxies, err)
	}
	c, err = LoadConfig(env("10.0.0.0/8, 192.168.1.7, ::1"))
	if err != nil || len(c.TrustedProxies) != 3 || c.TrustedProxies[1].String() != "192.168.1.7/32" ||
		c.TrustedProxies[2].String() != "::1/128" {
		t.Fatalf("parsed %v %v", c.TrustedProxies, err)
	}
	if _, err := LoadConfig(env("10.0.0.0/8,proxy.local")); err == nil || !strings.Contains(err.Error(), "CADENZA_TRUSTED_PROXIES") {
		t.Fatalf("a bad entry: %v", err)
	}
}
