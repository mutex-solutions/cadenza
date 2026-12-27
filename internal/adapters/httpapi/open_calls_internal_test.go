package httpapi

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestOpenCallsAreCappedPerAccount(t *testing.T) {
	var o openCalls
	leaves := make([]func(), 0, openCallsPerAccount)
	for range openCallsPerAccount {
		leave, err := o.enter("a", openCallsPerAccount)
		if err != nil {
			t.Fatal(err)
		}
		leaves = append(leaves, leave)
	}
	if _, err := o.enter("a", openCallsPerAccount); !kernel.Is(err, kernel.KindRateLimited) || !strings.Contains(err.Error(), "are open on this account") {
		t.Fatalf("one call too many: %v, want it to say that too many are open", err)
	}
	if _, err := o.enter("b", openCallsPerAccount); err != nil {
		t.Fatalf("another account: %v", err)
	}
	for _, leave := range leaves {
		leave()
	}
	if _, left := o.by["a"]; left {
		t.Fatal("an account with nothing open is still counted")
	}
}
