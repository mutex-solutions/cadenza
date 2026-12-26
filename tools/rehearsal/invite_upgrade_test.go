package main

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"
)

func TestRehearsalAcceptsMatchingAddressRuleBeforeUpgrade(t *testing.T) {
	for _, release := range []string{"v0.3.8", "v0.3.9"} {
		t.Run(release, func(t *testing.T) {
			r := run{
				options: options{release: release},
				client:  newClient("https://example.test", newReport(io.Discard), release),
				people:  []*person{{token: "owner"}, {token: "other"}},
				mail: &postbox{mails: map[string][]string{
					"sau@rehearsal.test":   {"/invites/abcdefghijklmnopqrst"},
					"truoc@rehearsal.test": {"123456"},
				}},
			}
			server := &inviteServer{legacy: release == "v0.3.8"}
			r.http.Transport = server
			r.claimInvites(t.Context(), invite{address: "truoc@rehearsal.test", token: "before"})
			if len(r.report.problems) != 0 {
				t.Fatal(r.report.problems)
			}
			want := []string{"Bearer other before", "Bearer other abcdefghijklmnopqrst"}
			if !server.legacy {
				want = slices.Insert(want, 1, "Bearer intended before")
			}
			if !slices.Equal(server.claims, want) {
				t.Errorf("claims %q, want %q", server.claims, want)
			}
		})
	}
}

type inviteServer struct {
	legacy bool
	claims []string
}

func (s *inviteServer) RoundTrip(req *http.Request) (*http.Response, error) {
	a := answer{status: http.StatusOK, body: `{"items":[],"id":"d_1","artifact_id":"t_1"}`}
	switch req.URL.Path {
	case "/api/v1/auth/email/code":
		a.body = `{"token":"intended"}`
	case "/api/v1/shared":
		if s.legacy && len(s.claims) > 0 {
			a.body = `{"items":[{}]}`
		}
	case "/api/v1/invites/claim":
		var in obj
		if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
			return nil, err
		}
		who := req.Header.Get("Authorization")
		s.claims = append(s.claims, who+" "+in.str("token"))
		if in.str("token") == "before" && (s.legacy || who == "Bearer intended") {
			a.body = `{"items":[{}]}`
		} else {
			a = answer{status: http.StatusForbidden, body: `{"error":{"kind":"forbidden","reason":"other_address"}}`}
		}
	}
	return a.RoundTrip(req)
}
