package mcphttp_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

// A held call keeps its id, so a long one is refused before a tool runs.
func TestLongRequestIDIsRefused(t *testing.T) {
	var ran atomic.Int64
	_, srv, sk := setupDeps(t, func(_ *testkit.Env, d *mcphttp.Deps) {
		d.HoldOpen = func(kernel.OwnerID) (func(), error) { ran.Add(1); return func() {}, nil }
	})
	const wait = `"method":"tools/call","params":{"name":"wait","arguments":{"question_id":"q_none","seconds":0}}`
	long := `"` + strings.Repeat("a", 1023) + `"` // 1,025 bytes with its quotes
	for name, body := range map[string]string{
		"a text":           `{"jsonrpc":"2.0","id":` + long + `,` + wait + `}`,
		"a number":         `{"jsonrpc":"2.0","id":1` + strings.Repeat("0", 1024) + `,` + wait + `}`,
		"escaped":          `{"jsonrpc":"2.0","id":"` + strings.Repeat(`\u0061`, 200) + `",` + wait + `}`,
		"named twice":      `{"jsonrpc":"2.0","id":` + long + `,"ID":1,` + wait + `}`,
		"after bad params": `{"jsonrpc":"2.0","params":[1],"id":` + long + `,"method":"tools/call"}`,
		"in a batch":       ` [{"jsonrpc":"2.0","id":1,` + wait + `},{"jsonrpc":"2.0","id":` + long + `,` + wait + `}]`,
		"a cancellation":   `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":` + long + `}}`,
		"before more":      `{"jsonrpc":"2.0","id":` + long + `,` + wait + `} more`,
		"a batch and more": `[{"jsonrpc":"2.0","id":` + long + `,` + wait + `}]]`,
	} {
		status, said := rawWith(t, "POST", srv.URL, sk, body, map[string]string{"MCP-Protocol-Version": "2025-03-26"})
		if status != http.StatusBadRequest || !strings.Contains(said, "request id is longer than 1 KB") {
			t.Errorf("%s: HTTP %d: %.200s", name, status, said)
		}
	}
	if ran.Load() != 0 {
		t.Errorf("%d calls ran", ran.Load())
	}
}

func TestUsualRequestIDsAreTaken(t *testing.T) {
	_, srv, sk := setup(t)
	for _, id := range []string{"0", "9007199254740993", `"1f0c2a52-6f0b-4c9e-9d7e-0d5c0f6b9a11"`, `"` + strings.Repeat("a", 1022) + `"`} {
		body := fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"method":"tools/call","params":{"name":"artifacts","arguments":{}}}`, id)
		status, said := rawWith(t, "POST", srv.URL, sk, body, nil)
		if status != http.StatusOK || !strings.Contains(said, `"id":`+id) {
			t.Errorf("id %.40s: HTTP %d: %.200s", id, status, said)
		}
		if status, said := rawWith(t, "POST", srv.URL, sk, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":`+id+`}}`, nil); status >= 300 {
			t.Errorf("cancelling %.40s: HTTP %d: %.200s", id, status, said)
		}
	}
}
