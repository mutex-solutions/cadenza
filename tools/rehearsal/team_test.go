package main

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// The other server's member signs in as the phone app, whose token lasts 15
// minutes: after an upgrade that took longer, each read uses a renewed one.
func TestTheTeamsMemberReadsWithARenewedSignIn(t *testing.T) {
	const site = "https://team.test"
	r := run{client: newClient("https://home.test", newReport(io.Discard), "v0.3.6"), people: []*person{{token: "owner"}}}
	r.team = &team{client: newClient(site, r.report, "v0.3.6"), id: "h_team", lan: &person{token: "ended", refresh: "kept"},
		pages: []teamPage{{url: site + "/p/0"}, {url: site + "/p/1"}, {url: site + "/p/2"}}}
	r.http.Transport = standIn(func(*http.Request) string { return `{"id":"x","link":"` + site + `/p/new"}` })
	var reads []string
	r.team.http.Transport = standIn(func(q *http.Request) string {
		switch path := strings.TrimPrefix(q.URL.Path, "/api/v1"); path {
		case "/auth/app/token":
			var in obj
			if err := json.NewDecoder(q.Body).Decode(&in); err != nil {
				t.Error(err)
			}
			if in.str("grant") != "refresh_token" || in.str("refresh_token") != "kept" || q.UserAgent() != "Cadenza/0.3.6 (Android)" {
				t.Errorf("renewed with %v by %q", in, q.UserAgent())
			}
			return `{"access_token":"renewed"}`
		case "/shared":
			reads = append(reads, q.Header.Get("Authorization"))
		}
		return "{}"
	})
	r.useUpgradedTeam(t.Context(), 1)
	if want := slices.Repeat([]string{"Bearer renewed"}, 3); !slices.Equal(reads, want) {
		t.Errorf("Shared with you was read with %q, want %q", reads, want)
	}
}
