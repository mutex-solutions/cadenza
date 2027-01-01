package template

import (
	"encoding/json"
	"strings"
	"testing"
)

// A number no float holds hides nothing else of the post: its files are found.
func TestFilesBesideANumberTooLargeForAFloat(t *testing.T) {
	sha := strings.Repeat("a", 64)
	image := `{"file":{"sha256":"` + sha + `","name":"a.png","type":"image/png","size":3}}`
	view := json.RawMessage(`{"template":"@pages","slots":[{"name":"n","block":"table","label":"N","value":{"columns":["N"],"rows":[[1e400]]}},` +
		`{"name":"shot","block":"image","label":"Shot","value":` + image + `}]}`)
	data := json.RawMessage(`{"n":{"columns":["N"],"rows":[[1e400]]},"shot":` + image + `}`)
	if got := ViewFiles(view); len(got) != 1 || got[0].SHA256 != sha {
		t.Errorf("view: %+v", got)
	}
	if got := DataFiles(view, data); len(got) != 1 || got[0].SHA256 != sha {
		t.Errorf("data: %+v", got)
	}
}
