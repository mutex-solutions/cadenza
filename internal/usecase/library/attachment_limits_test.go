package library

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// The name of a filled template is a short one where the attachment has it
// and where its view has it: one of them alone is refused too.
func TestCheckAttachmentsRefusesALongTemplateName(t *testing.T) {
	short, long := strings.Repeat("n", template.MaxShortChars), strings.Repeat("n", template.MaxShortChars+1)
	view := func(name string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"template":%q,"slots":[{"name":"x","block":"text","label":"X","value":{"md":"beside"}}]}`, name))
	}
	for name, tc := range map[string]struct {
		a  AttachmentView
		ok bool
	}{
		"as long as a name can be": {AttachmentView{Template: short, Data: view(short)}, true},
		"on the attachment":        {AttachmentView{Template: long, Data: view("t")}, false},
		"in the view":              {AttachmentView{Template: "t", Data: view(long)}, false},
		"on a file":                {AttachmentView{Template: long, File: &media.FileRef{Name: "a.png", Type: media.TypePNG}}, false},
	} {
		if err := CheckAttachments([]AttachmentView{tc.a}); tc.ok != (err == nil) || !tc.ok && !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
