package main

import (
	"strings"
	"testing"
)

func TestEverySubcommandRefuses(t *testing.T) {
	for args, want := range map[string]int{
		"serve": 1, "recheck": 1, "allow lan": 1, "reset": 1, "remove": 1, "words": 1,
		"": 2, "allow": 2, "serve now": 2, "help": 2,
	} {
		var said strings.Builder
		if got := run(strings.Fields(args), &said); got != want || said.Len() == 0 {
			t.Errorf("%q: exit %d, want %d; said %q", args, got, want, said.String())
		}
	}
}
