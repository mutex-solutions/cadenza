package main

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestSeedNeverPrintsTheOwnersPassword(t *testing.T) {
	const words = "made-up-owner-words"
	t.Setenv("CADENZA_OWNER_PASSWORD", words)
	for _, args := range [][]string{{"-h"}, {"--no-such-flag"}, {}} {
		var said strings.Builder
		err := cmdSeed(context.Background(), args, io.Discard, &said)
		if err == nil || strings.Contains(said.String()+err.Error(), words) {
			t.Errorf("seed %q: %v\n%s", args, err, said.String())
		}
		if len(args) > 0 && !strings.Contains(said.String(), "-password string") {
			t.Errorf("seed %q: the help was not written where the test reads: %q", args, said.String())
		}
	}
}

func TestSeedTakesThePasswordFromTheFlagFirst(t *testing.T) {
	t.Setenv("CADENZA_OWNER_PASSWORD", "from-the-environment")
	for flag, want := range map[string]string{"": "from-the-environment", "from-the-flag": "from-the-flag"} {
		if got := ownerPassword(flag); got != want {
			t.Errorf("--password %q: %q, want %q", flag, got, want)
		}
	}
}
