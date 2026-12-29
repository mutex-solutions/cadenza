package sharing

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit/memuse"
)

func TestAServersVeryLongNameIsRefusedAtLittleCost(t *testing.T) {
	s := NewService(Deps{Clock: kernel.NewFakeClock(time.Unix(1, 0))})
	name := strings.Repeat("e\u0302\u0301", 200_000)
	var err error
	n := memuse.Of(func() {
		_, err = s.RequestConnection(t.Context(), name, "", false)
	})
	if !kernel.Is(err, kernel.KindInvalid) || n > 1<<18 {
		t.Fatalf("%d KB, %v", n>>10, err)
	}
}
