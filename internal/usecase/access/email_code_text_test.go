package access

import (
	"strings"
	"testing"
)

// A code email asks for the code on Cadenza's own screen, so it must not say
// that Cadenza never asks for it: that makes the real screen look like a trick.
func TestCodeEmailsSayWhereTheCodeGoes(t *testing.T) {
	for name, text := range map[string]string{
		"sign in": signinCodeText("123 456", "", "https://cadenza.test", Client{}),
		"set up":  setupCodeText("123 456", "https://cadenza.test/l", "https://cadenza.test", Client{}),
	} {
		if strings.Contains(text, "never ask") {
			t.Errorf("%s: says Cadenza never asks for the code it asks for:\n%s", name, text)
		}
		if !strings.Contains(text, "Enter the code only on the screen where you asked for it. Never send it to anyone.") {
			t.Errorf("%s: doesn't say where the code goes:\n%s", name, text)
		}
	}
}
