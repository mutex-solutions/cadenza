package adminfacts

import (
	"context"
	"net"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"time"
)

// A stock Arch Linux has one setting for one command: visudo keeps the
// editor. A person there who must type a password is "no", as on every other
// system. The lines are what sudo 1.9 prints for such a setting.
func TestStockArchWithAPassword(t *testing.T) {
	out := "Matching Defaults entries for dana on box:\n" +
		"    secure_path=/usr/local/sbin\\:/usr/local/bin\\:/usr/bin\n\n" +
		"Runas and Command-specific defaults for dana:\n" +
		"    Defaults!/usr/bin/visudo env_keep+=\"SUDO_EDITOR EDITOR VISUAL\"\n\n" +
		"User dana may run the following commands on box:\n" +
		"    (ALL : ALL) ALL\n"
	if got := readSudo(dana, said{out: out}); got != no {
		t.Errorf("a stock Arch Linux, sudo with a password: %s, want no", got)
	}
}

// The socket of a container service at the system's place, given to the
// person with chown: the service behind it still runs as root. Who owns the
// socket says nothing about that; where it lies does. TestRootlessSocket has
// its socket in the person's own runtime folder.
func TestSocketGivenToThePerson(t *testing.T) {
	c := newComputer(t)
	at := path.Join(c.dir, "run/docker.sock")
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", at)
	must(t, err)
	defer l.Close()
	me := c.job.root
	c.job.root = 4244
	if me == 0 {
		must(t, os.Lchown(at, 4242, 4242))
	}
	who := dana
	who.uid = me
	if got := c.job.containers(context.Background(), who); got != yes {
		t.Errorf("the person owns the system's container socket: %s, want yes", got)
	}
}

// A question that comes while root's job is looking waits for the next run:
// its answer must not be older than the question.
func TestQuestionDuringTheLookWaits(t *testing.T) {
	c := newComputer(t)
	must(t, c.job.write(context.Background()))
	p := c.job.places
	const first, late = "AAAAAAAAAAAAAAAAAAAAAAAAAA", "BBBBBBBBBBBBBBBBBBBBBBBBBB"
	must(t, os.WriteFile(path.Join(p.Asked, first), nil, 0o600))
	inner := c.job.run
	c.job.run = func(ctx context.Context, program string, args ...string) (said, error) {
		if strings.HasSuffix(program, "bin/sudo") {
			must(t, os.WriteFile(path.Join(p.Asked, late), nil, 0o600))
		}
		return inner(ctx, program, args...)
	}
	must(t, c.job.write(context.Background()))
	if got := strings.Join(names(t, p.Answered), " "); got != first {
		t.Errorf("answered: %s; the late question got a fact from before it was asked", got)
	}
	if got := strings.Join(names(t, p.Asked), " "); got != late {
		t.Errorf("still asked: %q, want the late question", got)
	}
}

// The helper waits three seconds, said as a number: TestNobodyAnswers compares
// with the constant itself and passes for any value. So do the tests of the
// other limits.
func TestWaitsThreeSeconds(t *testing.T) {
	if patience != 3*time.Second || jobTime >= patience {
		t.Errorf("the helper waits %s and the job may take %s", patience, jobTime)
	}
	if maxFact != 256 || maxAsks != 32 || maxAnswers != 256 || keptFor != time.Minute || maxSaid != 64<<10 || maxLinks != 40 {
		t.Errorf("limits: %d %d %d %s %d %d", maxFact, maxAsks, maxAnswers, keptFor, maxSaid, maxLinks)
	}
}

// An answer appears in one step: the file that was there is replaced and not
// written over, or the helper could read half of one.
func TestAnswerAppearsInOneStep(t *testing.T) {
	c := newComputer(t)
	must(t, c.job.write(context.Background()))
	const name = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	must(t, c.job.answer(name, no))
	at := path.Join(c.job.places.Answered, name)
	before, err := os.Stat(at)
	must(t, err)
	must(t, os.Link(at, path.Join(c.dir, "before")))
	must(t, c.job.answer(name, yes))
	after, err := os.Stat(at)
	must(t, err)
	if old, _ := readFact(path.Join(c.dir, "before"), name, c.job.root); old != no || os.SameFile(before, after) {
		t.Errorf("the answer was written over: %s", old)
	}
	// Without its draft there is no answer at all, and never a part of one.
	must(t, os.Remove(at))
	must(t, os.MkdirAll(path.Join(c.job.places.Answered, "."+name, "x"), 0o700))
	if err := c.job.answer(name, yes); err == nil || slices.Contains(names(t, c.job.places.Answered), name) {
		t.Errorf("an answer without a draft: %v", err)
	}
}
