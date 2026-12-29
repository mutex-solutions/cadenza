package webapp

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestAddedServersAreOnlyPlainOrigins(t *testing.T) {
	for cookie, want := range map[string][]string{
		"": nil,
		"https://a.example|https://b.example:8443+https://files.example":                                                 {"https://a.example", "https://b.example:8443", "https://files.example"},
		"http://localhost:7380|http://127.0.0.1:9000":                                                                    {"http://localhost:7380", "http://127.0.0.1:9000"},
		"http://a.example|https:|*|https://*.example|https://a.example/x|https://a.example 'unsafe-inline'|javascript:1": nil,
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", sourcesCookie+"="+cookie)
		if got := AddedServers(r); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", cookie, got, want)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Cookie", sourcesCookie+"="+strings.Repeat("https://a.example|", 100))
	if got := AddedServers(r); len(got) != maxAdded {
		t.Errorf("%d origins, want at most %d", len(got), maxAdded)
	}
}

// The list is read only up to the length a browser keeps and until the most
// servers are found, so a long one costs a request no more than a short one.
func TestALongListOfAddedServersIsNotRead(t *testing.T) {
	cost := func(value string, want int) float64 {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", sourcesCookie+"="+value)
		return testing.AllocsPerRun(5, func() {
			if got := AddedServers(r); len(got) != want {
				t.Errorf("%d origins of %d bytes, want %d", len(got), len(value), want)
			}
		})
	}
	one := cost("https://a.example", 1)
	if n := cost(strings.Repeat("a|", 1<<19), 0); n > one {
		t.Errorf("a list of 1 MB took %.0f allocations, one server %.0f", n, one)
	}
	full := strings.Repeat("https://a.example|", maxAdded)
	most := cost(full, maxAdded)
	if n := cost(full+strings.Repeat("a|", (4096-len(full))/2), maxAdded); n > 2*most {
		t.Errorf("%.0f allocations with more behind the most servers, %.0f without", n, most)
	}
}

// A site without web sources doesn't look at the list.
func TestSiteWithoutWebSourcesIgnoresTheList(t *testing.T) {
	cost := func(cookie string) float64 {
		h := Site(SiteConfig{APIURL: "https://api.example.com"})
		r := httptest.NewRequest("GET", "/config.js", nil)
		r.Header.Set("Cookie", cookie)
		return testing.AllocsPerRun(20, func() { h.ServeHTTP(httptest.NewRecorder(), r) })
	}
	if with, without := cost(sourcesCookie+"=https://a.example|https://b.example"), cost("other_cookies=https://a.example|https://b.example"); with > without+3 {
		t.Errorf("%.0f allocations with the list, %.0f without", with, without)
	}
}

// The servers of a host's other ports each have their own list.
func TestAddedServersFollowThePort(t *testing.T) {
	for host, want := range map[string]string{"localhost": "https://a.example", "localhost:7380": "https://b.example", "[::1]:7381": "https://c.example"} {
		r := httptest.NewRequest("GET", "http://"+host+"/", nil)
		r.Header.Set("Cookie", "cadenza_sources=https://a.example; cadenza_sources_7380=https://b.example; cadenza_sources_7381=https://c.example")
		if got := AddedServers(r); !slices.Equal(got, []string{want}) {
			t.Errorf("%s: %q, want %q", host, got, want)
		}
	}
}
