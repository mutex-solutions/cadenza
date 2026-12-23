package spec

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestExitOf(t *testing.T) {
	for _, k := range kernel.Kinds {
		want := ExitError
		switch k {
		case kernel.KindUnavailable:
			want = ExitUnreachable
		case kernel.KindNotFound:
			want = ExitNotFound
		}
		if got := ExitOf(k); got != want {
			t.Errorf("ExitOf(%s) = %d, want %d", k, got, want)
		}
	}
}
