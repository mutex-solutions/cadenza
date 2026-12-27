package harness

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/budget"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An explanation for skipping a route in the load mix is not a budget.
func TestEveryRouteHasLatencyBudgets(t *testing.T) {
	measured := make(map[string]bool)
	for _, a := range Actions() {
		measured[a.Endpoint] = true
	}
	for _, e := range spec.Endpoints {
		if measured[e.Name] { // Action budgets are checked for every variant separately.
			continue
		}
		for _, engine := range []string{"sqlite", "postgres"} {
			b, ok := budget.For(engine, e.Name)
			if !ok || b.P50 <= 0 || b.P50 > b.P95 || b.P95 > b.P99 {
				t.Errorf("%s %s has no valid %s latency budget", e.Method, e.Path, engine)
			}
		}
	}
}

func TestRepeatableRoutesAreProbed(t *testing.T) {
	for _, e := range spec.Endpoints {
		switch e.Name {
		case "account-export", "people-find", "incoming-handle", "link-resolve", "admin-status":
			continue // A download, rate limit, host key, URL or external check.
		}
		if e.Method == "GET" && !strings.Contains(e.Path, "{") && Unmeasured[e.Name] != "" {
			t.Errorf("%s missing from probes: %s", e.Name, Unmeasured[e.Name])
		}
	}
	for _, name := range []string{
		"files", "synced-settings", "sharing", "trace", "artifact-copies", "first-share",
		"pictures-set", "notification-settings-set", "notification-settings-change",
		"retention-set", "artifact-unsent", "synced-settings-merge", "agent-publishing-seen",
	} {
		a, ok := byName(name)
		if !ok || a.Call == nil {
			t.Errorf("%s missing from probes", name)
			continue
		}
		b, _ := budget.For("postgres", name)
		if b.P95 > 25*time.Millisecond {
			t.Errorf("%s p95 budget too high: %s", name, b.P95)
		}
	}
}
