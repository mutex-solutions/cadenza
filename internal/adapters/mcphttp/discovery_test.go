package mcphttp_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// One stateless handler serves older initialize clients and newer discovery
// clients together. Neither request metadata nor client identity is cached.
func TestDiscoveryAcrossClientsAndVersions(t *testing.T) {
	_, srv, key := setup(t)
	var want []*mcp.Tool
	for _, version := range mcp.SupportedProtocolVersions() {
		for _, name := range []string{"claude-code", "codex-mcp-client", "unknown"} {
			t.Run(version+"/"+name, func(t *testing.T) {
				tr := &mcp.StreamableClientTransport{Endpoint: srv.URL, DisableStandaloneSSE: true, HTTPClient: &http.Client{Transport: bearer{key, http.DefaultTransport}}}
				cs, err := mcp.NewClient(&mcp.Implementation{Name: name, Version: "1"}, nil).Connect(t.Context(), tr, &mcp.ClientSessionOptions{ProtocolVersion: version})
				if err != nil {
					t.Fatal(err)
				}
				defer cs.Close()
				checkDiscovery(t, cs.InitializeResult(), version)
				list, err := cs.ListTools(t.Context(), nil)
				if err != nil {
					t.Fatal(err)
				}
				if want == nil {
					want = list.Tools
				}
				if len(list.Tools) != len(mcptools.ToolNames(true)) || !reflect.DeepEqual(want, list.Tools) {
					t.Fatal("tools changed across clients or versions")
				}
				if version == "2026-07-28" && list.Meta[mcp.MetaKeyServerInfo] == nil {
					t.Fatal("missing server metadata")
				}
				if version < "2026-07-28" && list.Meta[mcp.MetaKeyServerInfo] != nil {
					t.Fatal("unexpected server metadata")
				}
				if out, bad := call(t, cs, "artifacts", map[string]any{}); bad || !strings.Contains(out, `"threads"`) {
					t.Fatalf("artifacts: %.200s", out)
				}
			})
		}
	}
}

func checkDiscovery(t *testing.T, got *mcp.InitializeResult, version string) {
	t.Helper()
	if got.ProtocolVersion != version {
		t.Fatalf("negotiated %s, want %s", got.ProtocolVersion, version)
	}
	if tools := got.Capabilities.Tools; tools == nil || tools.ListChanged {
		t.Errorf("want a fixed tool list, got %+v", tools)
	}
}

func TestLargeOpenDoesNotChangeDiscovery(t *testing.T) {
	_, srv, key := setup(t)
	cs := connect(t, srv.URL, key)
	before, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("long text ", 9500) + "the end"
	raw, bad := call(t, cs, "post", map[string]any{"title": "Long note", "template": "note", "data": map[string]string{"body": body}})
	var post spec.ShowOutput
	if bad || json.Unmarshal([]byte(raw), &post) != nil {
		t.Fatalf("post: %.160s", raw)
	}
	raw, bad = call(t, cs, "open", map[string]any{"artifact": post.ThreadID})
	if bad || !json.Valid([]byte(raw)) || !strings.Contains(raw, body) {
		t.Fatalf("large answer missing or truncated (%d bytes)", len(raw))
	}
	after, err := cs.ListTools(t.Context(), nil)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("discovery changed: %v", err)
	}
}

func TestDiscoveryKeepsExamplesAsPlainJSON(t *testing.T) {
	_, srv, key := setup(t)
	w := message(srv.Config.Handler, key, `{"jsonrpc":"2.0","id":"catalog","method":"tools/list"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"id":"catalog"`) {
		t.Fatalf("list: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "<ref>") {
		t.Error("tools/list expanded the upload example into HTML escapes")
	}
}
