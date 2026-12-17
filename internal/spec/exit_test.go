package spec

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestExitOf(t *testing.T) {
	for _, k := range kernel.Kinds {
		want := ExitError
		if k == kernel.KindUnavailable {
			want = ExitUnreachable
		}
		if got := ExitOf(k); got != want {
			t.Errorf("ExitOf(%s) = %d, want %d", k, got, want)
		}
	}
}
