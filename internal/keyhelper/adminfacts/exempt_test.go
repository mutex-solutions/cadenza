package adminfacts

import "testing"

// sudo prints the number of a group with a backslash before the #. Its
// members become root without a password.
func TestExemptGroupByNumberAsSudoPrintsIt(t *testing.T) {
	for setting, want := range map[string]any{`exempt_group=\#4300`: yes, `exempt_group=\#4301`: no} {
		out := defaults + ", " + setting + may + "    (ALL) ALL\n"
		if got := readSudo(dana, said{out: out}); any(got) != want {
			t.Errorf("%s: %s, want %s", setting, got, want)
		}
	}
}
