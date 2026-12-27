package cli

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestPostStoredBlock(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/templates/old-card", spec.TemplateInfo{Name: "old-card", Kind: "block", Version: 2, Definition: json.RawMessage(`{"name":"old-card","use_for":"two\nlines","fields":[],"html":"Hi","sample":{}}`)})
	f.answer("GET /api/v1/templates/report-card", spec.TemplateInfo{Name: "report-card", Version: 1, Definition: json.RawMessage(`{"name":"report-card","use_for":"Reports","guide":"Fill card","slots":[{"block":"old-card","name":"card","required":true}],"example":{"card":{}}}`)})
	f.answer("POST /api/v1/posts", spec.ShowOutput{ThreadID: "t_1", PostID: "p_1"})
	for name, data := range map[string]string{"old-card": "{}", "report-card": `{"card":{}}`} {
		r := f.run("", "post", "--new", "--title", "Report", "--template", name, "--data", data)
		if r.code != 0 {
			t.Errorf("%s: %s%s", name, r.errOut.String(), r.out.String())
		}
	}
}
