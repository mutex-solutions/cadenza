package lifecycle

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// runner runs a program of the system and gives what it said, on both outputs.
type runner func(ctx context.Context, program string, args ...string) (string, error)

func run(ctx context.Context, program string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=C"}
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	said := strings.TrimSpace(string(out))
	if err != nil {
		return said, fmt.Errorf("%s %s: %w: %.300q", program, strings.Join(args, " "), err, said)
	}
	return said, nil
}
