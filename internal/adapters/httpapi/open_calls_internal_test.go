package httpapi

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestOpenCallsAreCappedPerAccount(t *testing.T) {
	var o openCalls
	leaves := make([]func(), 0, openCallsPerAccount)
	for range openCallsPerAccount {
		leave, err := o.enter("a")
		if err != nil {
			t.Fatal(err)
		}
		leaves = append(leaves, leave)
	}
	if _, err := o.enter("a"); !kernel.Is(err, kernel.KindRateLimited) {
		t.Fatalf("one call too many: %v", err)
	}
	if _, err := o.enter("b"); err != nil {
		t.Fatalf("another account: %v", err)
	}
	for _, leave := range leaves {
		leave()
	}
	if _, left := o.by["a"]; left {
		t.Fatal("an account with nothing open is still counted")
	}
}
