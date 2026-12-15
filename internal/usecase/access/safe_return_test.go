package access

import "testing"

// Browsers drop tabs and newlines from a Location and read a backslash as a
// slash, so "/\t/evil.example" would leave the server; every such return is
// replaced by "/".
func TestSafeReturnKeepsOnlyPathsOnThisServer(t *testing.T) {
	keep := []string{"/", "/settings", "/a/x1?tab=files#top", "/library?q=a%20b", "/t/abc/"}
	for _, p := range keep {
		if got := safeReturn(p); got != p {
			t.Errorf("safeReturn(%q) = %q, want it kept", p, got)
		}
	}
	refuse := []string{
		"", "settings", "https://evil.example", "//evil.example", "/\\evil.example", "\\/evil.example",
		"/\t/evil.example", "/\n/evil.example", "/\r/evil.example", "/\x00/evil.example", "/\x0b/evil.example",
		"/\x1f/evil.example", "/\x7f/evil.example", "/ok\x0c", "javascript:alert(1)", "/%zz",
	}
	for _, p := range refuse {
		if got := safeReturn(p); got != "/" {
			t.Errorf("safeReturn(%q) = %q, want /", p, got)
		}
	}
}
