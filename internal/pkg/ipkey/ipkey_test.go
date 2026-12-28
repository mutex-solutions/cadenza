package ipkey

import "testing"

func TestKey(t *testing.T) {
	cases := map[string]string{
		"203.0.113.9":             "203.0.113.9",
		"::ffff:203.0.113.9":      "203.0.113.9",
		"2001:db8:1:2::1":         "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff:1:2:3": "2001:db8:1:2::/64",
		"2001:db8:1:3::1":         "2001:db8:1:3::/64",
		"not an address":          "not an address",
		"":                        "",
	}
	for in, want := range cases {
		if got := Key(in); got != want {
			t.Errorf("Key(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNetwork(t *testing.T) {
	for in, want := range map[string]string{
		"2001:db8:1:2::1":    "2001:db8:1::/48",
		"2001:db8:1:ffff::9": "2001:db8:1::/48",
		"2001:db8:2::1":      "2001:db8:2::/48",
		"203.0.113.9":        "",
		"::ffff:203.0.113.9": "",
		"not an address":     "",
	} {
		if got := Network(in); got != want {
			t.Errorf("Network(%q) = %q, want %q", in, got, want)
		}
	}
}
