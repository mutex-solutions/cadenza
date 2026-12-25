package httpapi_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The owner's view of agents publishing without asking: where it is on, the
// links agents made and Remove link. An app learns from the version that the
// server has it, and agents see none of it.
func TestAgentPublishingOverHTTP(t *testing.T) {
	w := newWorld(t)
	var v spec.Version
	w.home.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	if !slices.Contains(v.Features, spec.FeatureAgentPublishing) {
		t.Fatalf("the version doesn't name agents' publishing: %v", v.Features)
	}
	var on spec.AgentPublishing
	w.home.mustCall(t, "GET", "/api/v1/agent-publishing", w.owner, nil, &on)
	if !on.On || on.Notice || len(on.Hosts) != 1 || on.Hosts[0].ID != w.hostID {
		t.Fatalf("agents' publishing: %+v", on)
	}
	w.home.mustCall(t, "POST", "/api/v1/agent-publishing/seen", w.owner, nil, nil)

	var out spec.AgentShareOutput
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/share", w.agent, spec.AgentShareInput{To: "Mutex", Sync: true}, &out)
	if out.Status != spec.SharePublished || !out.Sync {
		t.Fatalf("a link that keeps up to date: %+v", out)
	}
	var links spec.SentCopyList
	w.home.mustCall(t, "GET", "/api/v1/agent-links", w.owner, nil, &links)
	if len(links.Copies) != 1 || links.Copies[0].Link != out.Link || links.Copies[0].SentBy == "" || links.Copies[0].MachineID == "" {
		t.Fatalf("agents' links: %+v", links)
	}
	w.home.mustCall(t, "DELETE", "/api/v1/copies/"+links.Copies[0].ID, w.owner, nil, nil)
	links = spec.SentCopyList{}
	w.home.mustCall(t, "GET", "/api/v1/agent-links", w.owner, nil, &links)
	if len(links.Copies) != 0 {
		t.Fatalf("a removed link is still listed: %+v", links)
	}
	for method, path := range map[string]string{"GET": "/api/v1/agent-links", "POST": "/api/v1/agent-publishing/seen"} {
		if code, _ := w.home.call(t, method, path, w.agent, nil, nil); code != http.StatusForbidden {
			t.Errorf("an agent calls %s: %d", path, code)
		}
	}
}
