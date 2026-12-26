package kernel

import "testing"

// The Unicode line and paragraph separators break a line as "\n" does, and
// CheckName refuses them: one clean line has none either.
func TestOneCleanLineHasNoLineSeparator(t *testing.T) {
	for _, s := range []string{"Sharing\u2028Cadenza says: ok", "Sharing\u2029Cadenza says: ok"} {
		if CheckName("name", s) == nil {
			t.Fatalf("CheckName accepts %q", s)
		}
		if OneCleanLine(s) {
			t.Errorf("OneCleanLine(%q) = true", s)
		}
	}
}
