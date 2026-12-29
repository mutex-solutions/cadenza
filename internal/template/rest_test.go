package template

import (
	"encoding/json"
	"strings"
	"testing"
)

func checkRerenderedBounds(t *testing.T, view json.RawMessage) {
	t.Helper()
	if err := CheckBounds(view); err != nil {
		t.Errorf("rerendered view cannot be sent: %v", err)
	}
}

func TestTheSentenceForTheRestDoesNotCountAsAPart(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
		part  string
	}{
		{"template", MaxSlots, `{"name":"x","block":"list","value":["a"]}`},
		{"layout", MaxLayoutBlocks, `{"added":true,"name":"x","block":"list","value":["a"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := raw(`{"template":"progress","slots":` + items(tc.limit+1, tc.part) + `}`)
			out, err := Rerender(view, upper{})
			if err != nil {
				t.Fatal(err)
			}
			checkRerenderedBounds(t, out)
			var v View
			if err := json.Unmarshal(out, &v); err != nil || len(v.Slots) != tc.limit+1 {
				t.Fatalf("got %d parts including the sentence: %v", len(v.Slots), err)
			}
			rest := &v.Slots[tc.limit]
			if !rest.Added {
				t.Error("the sentence belongs to the page, not its template")
			}
			// Earlier versions stored the sentence without the added flag.
			rest.Added = false
			checkRerenderedBounds(t, mustJSON(t, v))
			rest.Value = Markdown{MD: "another part"}
			if CheckBounds(mustJSON(t, v)) == nil {
				t.Error("an ordinary part with the same name must still count")
			}
		})
	}
}

func TestAFormSavedAgainLeavesTheSentenceForTheRestBehind(t *testing.T) {
	const part = `{"name":"x","block":"list","value":["a"]}`
	const added = `{"added":true,"name":"y","block":"list","value":["a"]}`
	filled := raw(`{"template":"progress","slots":` + items(MaxSlots, part) + `}`)
	for name, slots := range map[string]string{
		"template": items(MaxSlots+1, part),
		"layout":   strings.TrimSuffix(items(MaxSlots, part), "]") + "," + strings.TrimPrefix(items(MaxLayoutBlocks, added), "["),
	} {
		t.Run(name, func(t *testing.T) {
			cut, err := Rerender(raw(`{"template":"progress","slots":`+slots+`}`), upper{})
			if err != nil || !strings.Contains(string(cut), strings.ToUpper(leftOut)) {
				t.Fatalf("the view is not cut: %v", err)
			}
			out, err := EditView(cut, filled, false, 0)
			if err != nil {
				t.Fatalf("the form cannot be saved: %v", err)
			}
			var before, after View
			if err := json.Unmarshal(cut, &before); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(out, &after); err != nil {
				t.Fatal(err)
			}
			if len(after.Slots) != len(before.Slots)-1 || strings.Contains(string(out), leftOut) {
				t.Errorf("%d parts became %d; the sentence stays: %v", len(before.Slots), len(after.Slots), strings.Contains(string(out), leftOut))
			}
			checkRerenderedBounds(t, out)
		})
	}
}
