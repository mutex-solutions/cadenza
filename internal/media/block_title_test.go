package media

import (
	"encoding/json"
	"testing"
)

// A block somebody filled keeps working whatever title it was saved with; a
// text that never was a title is refused.
func TestAFilledBlockKeepsItsStoredTitle(t *testing.T) {
	for title, ok := range map[string]bool{"": true, "Báo cáo": true, "Weekly\u200breport": true,
		" padded": false, "a\u202eb": false, "a\nb": false, "\u3164": false} {
		f := FileRef{Name: "card-1.block.html", Size: 1, SHA256: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", Type: TypeHTML,
			Block: &BlockUse{Name: "card", Title: title, Version: 1, Data: json.RawMessage(`{}`)}}
		if err := f.Validate(); (err == nil) != ok {
			t.Errorf("%q: %v, want accepted %v", title, err, ok)
		}
	}
}
