package mcptools

import (
	"strings"
	"testing"
)

func TestDrawHidesKeys(t *testing.T) {
	cs, _ := connect(t, false)
	secret := "sk-ant-" + "api03-" + strings.Repeat("x", 30)
	result := call(t, cs, "draw", map[string]any{"artifact": "t_1", "base_version": 1, "add": []map[string]string{{"type": "text", "text": secret}}, "set": []map[string]string{{"id": "a", "text": secret}}})
	if result.IsError || !redactedOK(text(result), secret) || strings.Count(text(result), "[redacted api-key]") != 2 {
		t.Fatalf("expected both drawing labels to be redacted: %s", text(result))
	}
}
