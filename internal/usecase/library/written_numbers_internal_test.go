package library

import (
	"encoding/json"
	"testing"
)

// Two long numbers that differ only in their last digit are a change.
func TestSameViewReadsEveryDigit(t *testing.T) {
	view := func(n string) json.RawMessage {
		return json.RawMessage(`{"slots":[{"name":"n","value":{"rows":[[` + n + `]]}}]}`)
	}
	if sameView(view("12345678901234567890"), view("12345678901234567891")) {
		t.Error("another number was taken for the same view")
	}
	if !sameView(view("1e400"), view(" 1e400 ")) {
		t.Error("the same view was taken for a change")
	}
}
