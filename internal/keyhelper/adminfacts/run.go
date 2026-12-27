package adminfacts

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

const maxSaid = 64 << 10 // bytes a program may answer

var errLong = errors.New("the answer is too long")

// said is what a program answered.
type said struct {
	out, errs string
	exit      int
}

// runner runs a program. An error means there is no answer to read.
type runner func(ctx context.Context, program string, args ...string) (said, error)

// run gives the program nothing of the job's own surroundings, and the
// language the answers are read in.
func run(ctx context.Context, program string, args ...string) (said, error) {
	var out, errs capped
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=C"}
	cmd.Stdout, cmd.Stderr, cmd.WaitDelay = &out, &errs, 100*time.Millisecond
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || !exit.Exited()) {
		return said{}, err
	}
	if out.over || errs.over {
		return said{}, errLong
	}
	return said{out: out.kept.String(), errs: errs.kept.String(), exit: cmd.ProcessState.ExitCode()}, nil
}

// capped refuses to grow past maxSaid. The buffer isn't embedded: its own
// ways to be filled know no limit.
type capped struct {
	kept bytes.Buffer
	over bool
}

func (c *capped) Write(b []byte) (int, error) {
	if c.over = c.over || c.kept.Len()+len(b) > maxSaid; c.over {
		return 0, errLong
	}
	return c.kept.Write(b)
}
