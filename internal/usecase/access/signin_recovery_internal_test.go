package access

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// A recovery code signs somebody in, so it is hidden like a key wherever it
// was pasted, each one of a list too.
func TestRecoveryCodesAreFoundInText(t *testing.T) {
	codes := make([]string, recoveryCodes)
	for i := range codes {
		codes[i] = codeWithDigit()
	}
	text := "Codes:\n" + strings.Join(codes, "\n") + "\n(" + codeWithDigit() + ")."
	if found := media.ScanText(text); len(found) != recoveryCodes+1 || found[0].Rule != "recovery-code" {
		t.Errorf("found %+v in %q", found, text)
	}
	for _, plain := range []string{"a-b-c-d-e-f", "https://a.example/plans-about-three-local-builds", "-", strings.Repeat("-", 40), "abcde-fghij-klmno-pqrst-uvwxyz2"} {
		if found := media.ScanText(plain); len(found) != 0 {
			t.Errorf("%q: %+v", plain, found)
		}
	}
}

// codeWithDigit is a new code with a digit, as nearly all have.
func codeWithDigit() string {
	for {
		if code := newRecoveryCode(); strings.ContainsAny(code, "234567") {
			return code
		}
	}
}
