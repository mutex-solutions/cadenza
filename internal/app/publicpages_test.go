package app

import "testing"

// A share request's page links to the web app: on its own address when it
// is served apart from the API, else on the API's.
func TestWebAppURL(t *testing.T) {
	c := Config{PublicURL: "https://api.cadenza.test"}
	if got := c.webAppURL(); got != "https://api.cadenza.test" {
		t.Fatalf("one origin: %q", got)
	}
	c.Hosted.WebURL = "https://app.cadenza.test"
	if got := c.webAppURL(); got != "https://app.cadenza.test" {
		t.Fatalf("split: %q", got)
	}
}
