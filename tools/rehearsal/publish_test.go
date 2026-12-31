package main

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// From v0.3.25 on an agent asks first where its owner has not said that it may
// publish; before, it published at once.
func TestAnAgentPublishesByItselfOnEveryRelease(t *testing.T) {
	for release, asksFirst := range map[string]bool{"v0.3.24": false, "v0.3.25": true, "v0.3.26": true} {
		t.Run(release, func(t *testing.T) {
			free, other := &person{token: "free", agents: []*agent{{key: "free agent"}}}, &person{token: "other", agents: []*agent{{key: "other agent"}}}
			r := run{
				options: options{release: release},
				client:  newClient("https://example.test", newReport(io.Discard), release),
				people:  []*person{{token: "admin"}, free, other},
			}
			allowed, changed := !asksFirst, false
			r.http.Transport = standIn(func(q *http.Request) string {
				who := q.Header.Get("Authorization")
				switch q.Method + " " + q.URL.Path {
				case "GET /api/v1/share-hosts":
					return `{"hosts":[{"id":"h","name":"here"}]}`
				case "POST /api/v1/share-hosts/h":
					var in obj
					if err := json.NewDecoder(q.Body).Decode(&in); err != nil {
						t.Error(err)
					}
					if who == "Bearer free" {
						allowed, changed = in["agents_may_publish"] == true, true
					}
				case "POST /api/v1/posts":
					return `{"thread":"t"}`
				case "POST /api/v1/artifacts/t/share":
					if who == "Bearer free agent" && allowed {
						return `{"status":"shared","link":"/p/x"}`
					}
					return `{"status":"waiting","request_id":"q"}`
				}
				return "{}"
			})
			r.agentShares(t.Context())
			if len(r.links) != 1 || r.links[0].url != "/p/x" {
				t.Errorf("the page an agent published has the links %+v, want /p/x", r.links)
			}
			if changed != asksFirst {
				t.Errorf("its owner changed the setting: %v, want %v", changed, asksFirst)
			}
		})
	}
}
