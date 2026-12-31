package httpapi_test

import (
	"strings"
	"testing"
)

// Servers are connected by code in Settings → Sharing; the page that made
// host keys by hand is gone, so no error sends anybody there.
func TestACallWithoutAHostKeySaysToConnectByCode(t *testing.T) {
	w := newTogether(t)
	said := w.answer(t, "POST", "/api/v1/incoming/copies", w.anaToken)
	if !strings.Contains(said, "Settings → Sharing") || !strings.Contains(said, "by code") || strings.Contains(said, "Sources") {
		t.Errorf("a person's token on another server's call: %s", said)
	}
}
