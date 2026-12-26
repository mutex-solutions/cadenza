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

func TestAnEarlierInviteKeepsItsAddressRule(t *testing.T) {
	for _, c := range []struct {
		release string
		reply   answer
		want    int
	}{
		{"v0.3.8", answer{200, `{}`}, 4},
		{"v0.3.9", answer{403, `{"error":{"reason":"other_address"}}`}, 3},
	} {
		r := run{client: newClient("https://home.test", newReport(io.Discard), c.release), options: options{release: c.release}}
		r.http.Transport = c.reply
		got := r.claimBefore(t.Context(), invite{token: "before"}, &person{token: "other"}, 3)
		if got != c.want || len(r.report.problems) != 0 {
			t.Errorf("%s: expected %d items, got %d, problems %v", c.release, c.want, got, r.report.problems)
		}
	}
}

type teamAnswers func(*http.Request) answer

func (a teamAnswers) RoundTrip(q *http.Request) (*http.Response, error) { return a(q).RoundTrip(q) }

func TestAHostWithPageSettingsStillTakesChangesBeforeItsUpgrade(t *testing.T) {
	const release = "v0.3.9"
	r := run{client: newClient("https://home.test", newReport(io.Discard), release), options: options{release: release}, people: []*person{{token: "owner"}}}
	r.team = &team{client: newClient("https://team.test", r.report, release), id: "host", pages: make([]teamPage, 4)}
	r.team.pages[0] = teamPage{copy: "untouched", url: "/p/untouched", text: "untouched"}
	r.team.pages[3] = teamPage{copy: "old", url: "/p/old", text: "before"}
	renewed, told, made := false, false, false
	r.http.Transport = standIn(func(q *http.Request) string {
		switch strings.TrimPrefix(q.URL.Path, "/api/v1") {
		case "/share-hosts/host/can":
			return `{"set_pages":true,"match_email":true,"tell":true}`
		case "/copies/old/renew":
			renewed = true
			return `{"link":"/p/new"}`
		case "/copies/old/tell":
			told = true
		case "/drafts":
			return `{"id":"d"}`
		case "/drafts/d/publish":
			return `{"artifact_id":"fresh"}`
		case "/artifacts/fresh/copies":
			made = true
			return `{"id":"made","link":"/p/made"}`
		}
		return `{}`
	})
	r.team.http.Transport = teamAnswers(func(q *http.Request) answer {
		switch q.URL.Path {
		case "/p/old":
			if renewed {
				return answer{404, ""}
			}
			return answer{403, ""}
		case "/p/new":
			return answer{200, "before"}
		case "/p/made":
			return answer{200, teamText + " mới 1"}
		default:
			return answer{200, "untouched"}
		}
	})
	r.tryTeamPages(t.Context(), 1)
	if !renewed || !told || !made || len(r.report.problems) != 0 {
		t.Fatalf("renewed %t, told %t, made %t: %v", renewed, told, made, r.report.problems)
	}
}
