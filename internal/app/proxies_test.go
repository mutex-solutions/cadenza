package app

import (
	"strings"
	"testing"
)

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
