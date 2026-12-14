package harness

import (
	"context"
	"errors"
	"testing"
)

func TestFailedSetupIsAnErrorNotASkip(t *testing.T) {
	a := Action{Name: "x", Endpoint: "me", Setup: func(context.Context, *World, int) error { return errors.New("refused") },
		Call: func(*World, int) Call { return Call{} }}
	r := probe(context.Background(), &World{}, a, 3)
	if r.SetupError != "refused" || r.Skipped != "" {
		t.Fatalf("result %+v", r)
	}
}
