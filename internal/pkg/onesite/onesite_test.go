package onesite

import "testing"

func TestSame(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"cadenza.example.com", "cadenza.example.com", true},
		{"cadenza.example.com", "cadenza-api.example.com", true},
		{"example.com", "api.example.com", true},
		{"App.Example.com.", "api.example.com", true},
		{"app.cadenza.localhost", "api.cadenza.localhost", true},
		{"app.tail1.ts.net", "api.tail1.ts.net", true},
		{"192.168.1.5", "192.168.1.5", true},
		{"nas", "nas", true},
		{"cadenza.example.com", "cadenza.example.org", false},
		{"one.co.uk", "two.co.uk", false},
		{"one.github.io", "two.github.io", false},
		{"cadenza.pages.dev", "api.example.com", false},
		{"10.0.1.5", "192.0.1.5", false},
		{"localhost", "127.0.0.1", false},
		{"nas", "mini", false},
	}
	for _, tc := range cases {
		if got := Same(tc.a, tc.b); got != tc.want {
			t.Errorf("Same(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
		if got := Same(tc.b, tc.a); got != tc.want {
			t.Errorf("Same(%q, %q) = %v, want %v", tc.b, tc.a, got, tc.want)
		}
	}
}

func TestSafariCountsNamesAsOneSiteOnlyUnderAListedEnding(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"app.example.com", "api.example.com", true},
		{"app.fritz.box", "api.fritz.box", true},
		{"app.me.duckdns.org", "api.me.duckdns.org", true},
		{"app.my.home.arpa", "api.my.home.arpa", true},
		{"home.lan", "Home.LAN.", true},
		{"nas", "nas", true},
		{"192.168.1.5", "192.168.1.5", true},
		{"app.home.lan", "api.home.lan", false},
		{"home.lan", "api.home.lan", false},
		{"app.home.local", "api.home.local", false},
		{"app.home.internal", "api.home.internal", false},
		{"app.cadenza.localhost", "api.cadenza.localhost", false},
		{"app.home.arpa", "api.home.arpa", false},
		{"app.nas", "api.nas", false},
		{"me-app.duckdns.org", "me-api.duckdns.org", false},
	} {
		if SameInSafari(tc.a, tc.b) != tc.want || SameInSafari(tc.b, tc.a) != tc.want {
			t.Errorf("SameInSafari(%q, %q) is not %v both ways", tc.a, tc.b, tc.want)
		}
	}
}

func TestAlone(t *testing.T) {
	for host, want := range map[string]bool{
		"api.home.lan": true, "home.local": true, "api.cadenza.localhost": true, "localhost": true, "nas": true,
		"192.168.1.5": true, "::1": true, "home.arpa": true, "duckdns.org": true,
		"api.example.com": false, "example.com": false, "api.fritz.box": false, "my.home.arpa": false, "me.duckdns.org": false,
	} {
		if got := Alone(host); got != want {
			t.Errorf("Alone(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestReadsAsAddress(t *testing.T) {
	for name, want := range map[string]bool{
		"www.example.com": true, "www.example": true, "my-www.example": true,
		"example.com": true, "example.com.": true, "example.com.tran": true, "example.com-x": true, "example.com_x": true,
		"help.example.co.uk": true, "example.dev": true, "quiet.place": true, "quiet.tran": false, "example.ck": true, "10.0.0.1": true,
		"mai": false, "mai.tran": false, "mai.tran-le": false, "mai_com": false, "com.mai": false, "mai.": false, "mai..tran": false,
		"evil.xn--p1ai": true, "evil.xn--fiqs8s": true, "evil.xn--p1ai-x": true, "evil.xn--p1ai_name": true,
		"evil。com": true, "evil．com": true, "evil｡com": true, "evil.рф": true,
		"evil.xn--p1ai.": true, "evil.xn--p1ai:443": true, "evil.com:443": true, "10.0.0.1:80": true,
		"Dr.No": true, "Node.js fan": false, "Nguyễn Văn An": false, "ليلى": false, "J. R. R. Tolkien": false,
		"mai.2024": false, "www": false, "awww": false,
	} {
		if got := ReadsAsAddress(name); got != want {
			t.Errorf("ReadsAsAddress(%q) = %v, want %v", name, got, want)
		}
	}
}
