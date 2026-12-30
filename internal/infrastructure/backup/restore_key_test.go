package backup

import (
	"strings"
	"testing"
)

func TestFitsServerKeyMessages(t *testing.T) {
	for _, tc := range []struct {
		name     string
		wrapped  bool
		backup   string
		supplied string
		want     string
	}{
		{"different key", true, "original", "supplied-mark", "restore stopped: the server key you supplied does not match this backup"},
		{"missing key", true, "original", "", "restore stopped: supply CADENZA_SECRET_KEY or CADENZA_SECRET_KEY_FILE (fingerprint original)"},
		{"missing fingerprint", true, "", "supplied-mark", "restore stopped: supply"},
		{"unexpected fingerprint", false, "original", "supplied-mark", "restore stopped: supply"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := Manifest{SecretsWrapped: tc.wrapped, KeyFingerprint: tc.backup}
			err := fits(m, Target{KeyFingerprint: tc.supplied}, true)
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) || strings.Contains(err.Error(), "supplied-mark") {
				t.Errorf("fits: %v", err)
			}
		})
	}
}
