package librarydomain

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestCheckRetentionTakesOnlyTheChoices(t *testing.T) {
	for _, d := range RetentionChoices {
		if err := CheckRetention(d); err != nil {
			t.Fatalf("%d days: %v", d, err)
		}
	}
	for _, d := range []int{-1, 1, 7, 29, 31, 365} {
		if err := CheckRetention(d); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%d days = %v, want invalid", d, err)
		}
	}
}
