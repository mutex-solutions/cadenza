package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// open shows the numbers of a table and of key numbers as they were written,
// for a person and as JSON, also with a link in the answer to put right.
func TestOpenShowsNumbersAsWritten(t *testing.T) {
	numbers := []string{"9007199254740993", "12345678901234567890", "0.12345678901234567891", "1e400", "-0", "120"}
	data := `{"template":"data-report","version":1,"slots":[{"name":"t","label":"T","block":"table","value":{"columns":["N"],"rows":[[` +
		strings.Join(numbers, "],[") + `]]}},{"name":"m","label":"M","block":"metrics","value":[{"label":"big","value":12345678901234567890,"before":"007"}]}]}`
	f := newFakeAPI(t)
	f.answer("GET "+openPath, spec.ArtifactContent{Artifact: spec.ArtifactEntry{ID: openID, Title: "Ids", Access: spec.AccessRead, UpdatedAt: 1767225600000},
		Version: 1, Posts: []spec.PostView{{ID: "p_1", Seq: 1, Attachments: []spec.AttachmentView{{Template: "data-report", Version: 1, Data: json.RawMessage(data)}}}}})
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
	text, asJSON := f.runText("open", openID).out.String(), f.run("", "open", openID).out.String()
	for _, n := range numbers {
		if !strings.Contains(text, " "+n+"\n") {
			t.Errorf("%s is missing in the text:\n%s", n, text)
		}
		if !strings.Contains(asJSON, "["+n+"]") {
			t.Errorf("%s is missing in the JSON:\n%s", n, asJSON)
		}
	}
	if !strings.Contains(text, "big: 12345678901234567890 (before 007)") {
		t.Errorf("the key number is missing in:\n%s", text)
	}
	if strings.Contains(text, "1767225600000") {
		t.Errorf("a time is shown as milliseconds:\n%s", text)
	}
}

// What goes through a map on its way out keeps its numbers.
func TestAddedFieldsKeepNumbersAsWritten(t *testing.T) {
	const n = "12345678901234567890"
	v, err := withWarnings(map[string]any{"data": json.RawMessage(n), "url": "http://localhost:1/a/t_1"}, []string{"look"})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{}
	if b, _ := json.Marshal(a.reachableURLs(v)); !strings.Contains(string(b), `"data":`+n) {
		t.Errorf("warnings: %s", b)
	}
	type linked struct {
		URL  string          `json:"url"`
		Data json.RawMessage `json:"data"`
	}
	if b, _ := json.Marshal(a.reachableURLs(linked{"http://localhost:1/a/t_1", json.RawMessage(n)})); !strings.Contains(string(b), `"data":`+n) {
		t.Errorf("link: %s", b)
	}
}

// A number stays as it was written on the whole way: posted from a file or by
// an agent's MCP client, stored, and opened both ways.
func TestPostedNumbersStayAsWritten(t *testing.T) {
	w := newWorld(t)
	w.login()
	page := func(rows string) string {
		return `{"$pages":[{"id":"p","title":"P","blocks":[{"name":"t","block":"table","label":"T","value":{"columns":["N"],"rows":` + rows + `}}]}]}`
	}
	const rows = `[[12345678901234567890],[-0],[0.12345678901234567891]]`
	const more = `[[12345678901234567890],[1e400]]` // an MCP client's own check refuses 1e400
	cs, _ := w.mcpClient("Claude Desktop")
	byFile, code := w.run("post", "--title", "From a file", "--data", "@"+w.writeFile("big.json", []byte(page(more))))
	eq(t, "exit", code, 0)
	byTool := tool(t, cs, "post", map[string]any{"title": "From a tool", "data": json.RawMessage(page(rows))})
	for name, posted := range map[string][2]string{"file": {byFile, more}, "tool": {byTool, rows}} {
		var out spec.ShowOutput
		must(t, json.Unmarshal([]byte(posted[0]), &out))
		rows := posted[1]
		if got, _ := w.run("open", out.ThreadID); !strings.Contains(got, rows) {
			t.Errorf("%s, opened by the CLI: %s", name, got)
		}
		if got := tool(t, cs, "open", map[string]any{"artifact": out.ThreadID}); !strings.Contains(got, rows) {
			t.Errorf("%s, opened over MCP: %s", name, got)
		}
	}
}
