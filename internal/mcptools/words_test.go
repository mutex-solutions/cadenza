package mcptools

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestUploadToolsOnlyOfferWritableFileFields(t *testing.T) {
	for _, remote := range []bool{false, true} {
		cs, _ := connect(t, remote)
		res, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range res.Tools {
			if tool.Name != "post" && tool.Name != "upload" {
				continue
			}
			raw, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), `"drawing"`) || strings.Contains(string(raw), `"block"`) || !strings.Contains(string(raw), `"sha256"`) {
				t.Errorf("%s should describe upload fields without read-only drawing or block data", tool.Name)
			}
		}
	}
}

// The post tool's description names only arguments the tool has: an agent
// that reads "artifact" or "retry_id" there loses a call on each.
func TestPostToolNamesOnlyItsOwnArguments(t *testing.T) {
	cs, _ := connect(t, false)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		if tool.Name != "post" {
			continue
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(tool.Description, "thread_id") {
			t.Errorf("the description doesn't say how to add a version: %s", tool.Description)
		}
		if !strings.Contains(strings.ToLower(tool.Description), "wait for your human") {
			t.Errorf("the description doesn't explain when to wait: %s", tool.Description)
		}
		for _, name := range regexp.MustCompile(`[a-z]+_[a-z_]+`).FindAllString(tool.Description, -1) {
			if _, ok := schema.Properties[name]; !ok {
				t.Errorf("the description names %q, which is no argument of post", name)
			}
		}
		if strings.Contains(tool.Description, "named with artifact") {
			t.Errorf("the description calls the argument artifact: %s", tool.Description)
		}
		return
	}
	t.Fatal("no post tool")
}

func TestToolsSayWhatTheyMarkRead(t *testing.T) {
	for _, remote := range []bool{false, true} {
		cs, _ := connect(t, remote)
		res, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		desc := map[string]string{}
		for _, tool := range res.Tools {
			desc[tool.Name] = tool.Description
		}
		for name, words := range map[string][]string{
			"open":  {"marks the version as read", "edit", "ask your human"},
			"inbox": {"picked up", "no preview"},
			"wait":  {"picked up"},
		} {
			for _, word := range words {
				if !strings.Contains(strings.ToLower(desc[name]), word) {
					t.Errorf("%s omits %q", name, word)
				}
			}
		}
	}
}

// A request that waits says how to wait for it: open again with seconds (the
// CLI says --wait), not the wait tool, which doesn't take the request's id.
func TestOpenThatWaitsSaysHowToWait(t *testing.T) {
	got, err := open(newOpener(), other, "need the prices", 0)
	if err != nil || got.Status != spec.OpenWaiting || !strings.Contains(got.Next, "open "+other+" again later, "+WaitWithSeconds) ||
		strings.Contains(got.Next, "cadenza wait") {
		t.Fatalf("%+v %v", got, err)
	}
}

// A wait over MCP says how long one call holds, not what the server does; the
// reply tool names the tool its id comes from.
func TestWaitAndReplySayWhatAnAgentNeeds(t *testing.T) {
	cs, _ := connect(t, false)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]string{}
	for _, tool := range res.Tools {
		schema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		said[tool.Name] = tool.Description + string(schema)
	}
	if !strings.Contains(said["wait"], "Each call waits at most 45 s; call again to keep waiting.") || strings.Contains(said["wait"], "30 s") {
		t.Errorf("wait: %s", said["wait"])
	}
	if !strings.Contains(said["reply"], "the comment's id from inbox") {
		t.Errorf("reply: %s", said["reply"])
	}
}
