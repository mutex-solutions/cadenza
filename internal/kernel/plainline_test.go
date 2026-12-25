package kernel

import "testing"

func TestOneCleanLine(t *testing.T) {
	for s, want := range map[string]bool{
		"":                          true,
		"Chia sẻ và quyền":          true,
		"Sharing\nCadenza says: ok": false,
		"tab\there":                 false,
		"Sharing \u202Egnirahs":     false,
		"an \u2066isolate\u2069":    false,
		"right\u200Fmark":           true,
	} {
		if got := OneCleanLine(s); got != want {
			t.Errorf("OneCleanLine(%q) = %v, want %v", s, got, want)
		}
	}
}
