package template

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// What is remembered says the same as filling the block does, for each block
// and each data on its own, and takes only so much room.
func TestWhatFitsABlockIsRemembered(t *testing.T) {
	saved := func(html, fields string) CustomBlock {
		b, err := StoredBlock("card", json.RawMessage(`{"name":"card","fields":[`+fields+`],"html":"`+html+`","sample":{}}`))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	day := saved("{{day}}", `{"name":"day","type":"text","required":true}`)
	long := saved(strings.Repeat("{{day}}", 200), `{"name":"day","type":"text","required":true}`)
	unsaved := day
	unsaved.digest = [32]byte{}
	var f fitMemo
	for _, b := range []CustomBlock{day, long, unsaved} {
		for _, data := range []string{`{"day":"Monday"}`, `{}`, `{"week":1}`, `{"day":"` + strings.Repeat("x", 5000) + `"}`} {
			_, _, want := FillPictures(b, json.RawMessage(data))
			for range 2 {
				if got := f.check(b, []byte(data)); fmt.Sprint(got) != fmt.Sprint(want) {
					t.Errorf("%.20s: %v, want %v", data, got, want)
				}
			}
		}
	}
	if len(f.kept) != 8 {
		t.Errorf("%d kept, want 8: four for each saved block", len(f.kept))
	}
	for i := range maxFits + 10 {
		f.keep([32]byte{byte(i), byte(i >> 8), 1}, nil)
	}
	if len(f.kept) != maxFits {
		t.Errorf("%d kept, want at most %d", len(f.kept), maxFits)
	}
}
