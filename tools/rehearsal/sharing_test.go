package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

// standIn stands in for the server.
type standIn func(*http.Request) string

func (f standIn) RoundTrip(q *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(f(q)))}, nil
}

func TestAnAdminTakesDownOnlySomebodyElsesPage(t *testing.T) {
	admin, other := &person{token: "admin"}, &person{token: "other"}
	r := run{client: newClient("https://example.test", newReport(io.Discard)), people: []*person{admin, other}, links: []publicLink{
		{owner: admin, url: "mine", live: true}, {owner: admin, url: "also mine", live: true},
		{owner: other, url: "removed"}, {owner: other, url: "theirs", live: true},
	}}
	var asked []string
	r.http.Transport = standIn(func(q *http.Request) string {
		var in obj
		if err := json.NewDecoder(q.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		asked = append(asked, strings.TrimSpace(q.URL.Path+" "+in.str("url")+in.str("action")))
		return `{"id":"` + in.str("url") + `"}`
	})
	r.takeDown(t.Context())
	if want := []string{"/api/v1/reports mine", "/api/v1/reports theirs", "/api/v1/reports/theirs/decide disable"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
	var live []string
	for _, l := range r.links {
		if l.live {
			live = append(live, l.url)
		}
	}
	if want := []string{"mine", "also mine"}; !slices.Equal(live, want) {
		t.Errorf("still open: %q, want %q", live, want)
	}
}

func TestThePhoneIsOfTheReleaseTheRehearsalStartsFrom(t *testing.T) {
	script, err := os.ReadFile("../../scripts/upgrade-rehearsal.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(script), "\nrelease=v")
	release, _, _ := strings.Cut(rest, "\n")
	c := newClient("https://example.test", newReport(io.Discard))
	c.app = true
	c.http.Transport = standIn(func(q *http.Request) string {
		if want := "Cadenza/" + release + " (Android)"; q.UserAgent() != want {
			t.Errorf("the phone says %q, want %q", q.UserAgent(), want)
		}
		return "{}"
	})
	if _, _, err := c.call(t.Context(), "", "GET", "/version", nil); err != nil {
		t.Fatal(err)
	}
}
