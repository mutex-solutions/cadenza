package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const weekly = `{"name":"weekly","use_for":"A week","guide":"Say it.","slots":[{"name":"done","block":"text","required":true}],"example":{"done":"a"}}`

// The CLI says that a changed template waits, also with a server from before
// it said more than "waits".
func TestAddTemplateSaysThatAChangeWaits(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/templates", spec.MakeTemplateOutput{Kind: "template", Name: "weekly", Version: 2, Waits: true})
	r := f.run(weekly, "add-template", "-")
	var out struct{ Next string }
	if err := json.Unmarshal(r.out.Bytes(), &out); err != nil || !strings.HasPrefix(out.Next, `version 2 of "weekly" waits until your human chooses it in Templates; until then posts can't use it`) {
		t.Fatalf("%v %s%s", err, r.out.String(), r.errOut.String())
	}
}

func TestAPostForAWaitingTemplateNamesIt(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/templates/weekly", map[string]any{"kind": "template", "name": "weekly", "version": 1, "source": "agent", "waiting": 2,
		"definition": json.RawMessage(weekly)})
	const want = `use one of: done; version 2 of "weekly" waits until your human chooses it in Templates`
	r := f.run("", "post", "--title", "W", "--template", "weekly", "--data", `{"done":"a","mood":"ok"}`)
	var out struct{ Fix string }
	if err := json.Unmarshal(r.errOut.Bytes(), &out); err != nil || !strings.HasPrefix(out.Fix, want) {
		t.Errorf("CLI: %v %s", err, r.errOut.String())
	}
	_, err := mcpOf(t, f).Show(t.Context(), mcptools.ShowArgs{Title: "W", Template: "weekly", Data: map[string]any{"done": "a", "mood": "ok"}})
	if s := toolError(t, err); !strings.Contains(s, want) {
		t.Errorf("MCP: %s", s)
	}
}
