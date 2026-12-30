package cli

import (
	"testing"
)

func TestFileLinkAddresses(t *testing.T) {
	for host, allowed := range map[string]bool{
		"169.253.255.255": true, "169.254.0.0": false, "169.254.255.255": false, "169.255.0.0": true,
		"[fe7f::1]": true, "[fe80::]": false, "[febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff]": false, "[fec0::]": true,
		"[fe80::1%25home]": false, "[::ffff:169.254.0.1]": false, "127.0.0.1": true, "[::1]": true, "192.168.0.1": true, "10.0.0.1": true, "[fd00::1]": true,
	} {
		c := client{server: "http://" + host + ":8000"}
		if err := c.checkFileLink(t.Context(), c.server+"/file"); (err == nil) != allowed {
			t.Errorf("%s: allowed=%t, got %v", host, allowed, err)
		}
	}
}
