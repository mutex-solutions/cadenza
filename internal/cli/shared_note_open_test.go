package cli

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestOpenSaysWhetherASharedNoteCanBeSaved(t *testing.T) {
	for said, want := range map[string]string{`"can_save_note":true,`: `"can_save_note":true`, `"can_save_note":false,`: `"can_save_note":false`, "": ""} {
		f := newFakeAPI(t)
		f.handle("GET "+openPath, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"artifact":{"id":"`+openID+`","title":"Example","shared_by":"mai"},"version":1,"can_edit":false,`+said+
				`"posts":[{"id":"p_1","seq":1,"title":"Example","attachments":[],"created_at":1}]}`)
		})
		r := f.run("", "open", openID)
		out := r.out.String()
		if r.code != 0 || !strings.Contains(out, want) || (want == "" && strings.Contains(out, "can_save_note")) {
			t.Errorf("server says %q: exit %d, %s %s", said, r.code, out, r.errOut.String())
		}
		if strings.Contains(out, "note-save") != strings.HasSuffix(want, "true") {
			t.Errorf("server says %q: next step in %s", said, out)
		}
	}
}
