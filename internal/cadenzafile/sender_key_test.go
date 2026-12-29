package cadenzafile

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A sender's key has one spelling: what is remembered under it has one length,
// and one sender is never two.
func TestOpenTakesASenderKeyOnlyAsItIsWritten(t *testing.T) {
	good := ownKey()
	for name, k := range map[string]string{
		"line breaks":     good + strings.Repeat("\n", 1000),
		"a break inside":  good[:10] + "\r\n" + good[10:],
		"other last bits": good[:42] + string(good[42]+1) + "=",
	} {
		if raw, err := base64.StdEncoding.DecodeString(k); err != nil || !bytes.Equal(raw, key().Public().(ed25519.PublicKey)) {
			t.Fatalf("%s: not another spelling of the key: %v", name, err)
		}
		if _, err := Bytes(signed(t, k, `{}`), DefaultLimits); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Bytes(signed(t, good, `{}`), DefaultLimits); err != nil || len(good) != 44 {
		t.Errorf("a key of %d characters as it is written: %v", len(good), err)
	}
}
