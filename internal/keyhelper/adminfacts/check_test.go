package adminfacts

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func (c *computer) asker() asker { return asker{places: c.job.places, root: c.job.root} }

func names(t *testing.T, dir string) []string {
	t.Helper()
	all, err := os.ReadDir(dir)
	must(t, err)
	var out []string
	for _, e := range all {
		out = append(out, e.Name())
	}
	return out
}

// rootsJob answers as the service manager would start it, until the test ends.
func (c *computer) rootsJob(ctx context.Context) {
	for ctx.Err() == nil {
		if len(names(c.t, c.job.places.Asked)) > 0 {
			if err := c.job.write(ctx); err != nil {
				c.t.Error(err)
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Each question gets what is true at that moment, however often it is asked.
func TestFreshFactEachTime(t *testing.T) {
	c := newComputer(t)
	must(t, c.job.write(context.Background()))
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(context.Background())
		var job sync.WaitGroup
		job.Go(func() { c.rootsJob(ctx) })
		begin := time.Now()
		for i, want := range []keywire.Admin{no, yes, no, unknown, no} {
			c.answers.Store(map[keywire.Admin]*said{no: {out: withAll}, yes: {out: "NOPASSWD"}, unknown: {}}[want])
			if got := c.asker().check(ctx, 4242); got != want {
				t.Errorf("question %d: %s, want %s", i, got, want)
			}
		}
		stop()
		job.Wait()
		if took := time.Since(begin); took > 10*time.Second {
			t.Errorf("five questions took %s", took)
		}
	})
	if left := names(t, c.job.places.Asked); len(left) != 0 {
		t.Errorf("questions left: %v", left)
	}
}

// Without an answer it gives up after three seconds, and takes its question
// back.
func TestNobodyAnswers(t *testing.T) {
	c := newComputer(t)
	must(t, c.job.write(context.Background()))
	synctest.Test(t, func(t *testing.T) {
		begin := time.Now()
		if got := c.asker().check(context.Background(), 4242); got != unknown || time.Since(begin) != patience {
			t.Errorf("%s after %s", got, time.Since(begin))
		}
		ctx, stop := context.WithCancel(context.Background())
		stop()
		begin = time.Now()
		if got := c.asker().check(ctx, 4242); got != unknown || time.Since(begin) != 0 {
			t.Errorf("a caller who left: %s after %s", got, time.Since(begin))
		}
	})
	if left := names(t, c.job.places.Asked); len(left) != 0 {
		t.Errorf("questions left: %v", left)
	}
	must(t, os.RemoveAll(c.job.places.Asked))
	if got := c.asker().check(context.Background(), 4242); got != unknown {
		t.Errorf("no folder to ask in: %s", got)
	}
}

func TestOnlyAboutTheAllowedUser(t *testing.T) {
	c := newComputer(t)
	must(t, c.job.write(context.Background()))
	a := c.asker()
	if got := a.check(context.Background(), 0); got != yes {
		t.Errorf("root: %s", got)
	}
	synctest.Test(t, func(t *testing.T) {
		begin := time.Now()
		if got := a.check(context.Background(), 4243); got != unknown || time.Since(begin) != 0 {
			t.Errorf("another user: %s after %s", got, time.Since(begin))
		}
	})
	// The user is replaced while the question is out.
	synctest.Test(t, func(t *testing.T) {
		go func() {
			time.Sleep(time.Second)
			c.write("etc/allowed", "4243\n")
			for _, name := range names(t, a.places.Asked) {
				if err := c.job.answer(name, no); err != nil {
					t.Error(err)
				}
			}
		}()
		if got := a.check(context.Background(), 4242); got != unknown {
			t.Errorf("an answer about another user: %s", got)
		}
	})
}

func TestReadFact(t *testing.T) {
	c := newComputer(t)
	const name = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	good := `{"name":"` + name + `","admin":"no"}`
	file := path.Join(c.dir, "fact")
	for body, want := range map[string]keywire.Admin{
		good:                                    no,
		`{"name":"` + name + `","admin":"yes"}`: yes,
		`{"name":"` + name + `","admin":"maybe"}`: unknown,
		`{"name":"` + name + `"}`:                 unknown,
		`{"name":"another","admin":"no"}`:         unknown,
		`{"admin":"no"}`:                          unknown,
		`no`:                                      unknown,
		``:                                        unknown,
		good + strings.Repeat(" ", maxFact):       unknown,
	} {
		c.write("fact", body)
		if got, err := readFact(file, name, c.job.root); got != want || (err == nil) != (body == good || want == yes) {
			t.Errorf("%.80s: %s, %v", body, got, err)
		}
	}
	c.write("fact", good)
	if got, _ := readFact(file, name, c.job.root+1); got != unknown {
		t.Error("an answer that isn't root's")
	}
	must(t, os.Chmod(file, 0o666)) //nolint:gosec // what is refused
	if got, _ := readFact(file, name, c.job.root); got != unknown {
		t.Error("an answer others can write")
	}
	must(t, os.Chmod(file, 0o644)) //nolint:gosec // a good answer again
	must(t, os.Symlink(file, path.Join(c.dir, "link")))
	if got, _ := readFact(path.Join(c.dir, "link"), name, c.job.root); got != unknown {
		t.Error("an answer behind a link")
	}
	// Opening a pipe would wait for ever.
	must(t, syscall.Mkfifo(path.Join(c.dir, "pipe"), 0o600))
	if got, err := readFact(path.Join(c.dir, "pipe"), name, c.job.root); got != unknown || !errors.Is(err, errNotRoots) {
		t.Errorf("a pipe: %s, %v", got, err)
	}
}

func TestReadAllowed(t *testing.T) {
	for body, want := range map[string]bool{
		"4242\n": true, "0\n": true, "4294967294\n": true,
		"4294967295\n": false, "4294967296\n": false, "4242": false, "04242\n": false, "+1\n": false, "-1\n": false, "dana\n": false, "": false, "\n": false, "1\n\n": false,
	} {
		if _, err := parseAllowed(body); (err == nil) != want {
			t.Errorf("%q: %v", body, err)
		}
	}
}

func TestWriteMakesTheFolders(t *testing.T) {
	c := newComputer(t)
	p := c.job.places
	must(t, c.job.write(context.Background()))
	for dir, mode := range map[string]os.FileMode{path.Dir(p.Asked): 0o755, p.Asked: 0o700, p.Answered: 0o755} {
		if about, err := os.Lstat(dir); err != nil || about.Mode().Perm() != mode || !about.IsDir() {
			t.Errorf("%s: %v, %v", dir, about, err)
		}
	}
	must(t, os.Chmod(p.Answered, 0o777)) //nolint:gosec // what is put right
	must(t, c.job.write(context.Background()))
	if about, err := os.Lstat(p.Answered); err != nil || about.Mode().Perm() != 0o755 {
		t.Errorf("not put right: %v, %v", about, err)
	}
	// A link in place of the folder would lead root elsewhere.
	must(t, os.Remove(p.Answered))
	must(t, os.Symlink(c.dir, p.Answered))
	if err := c.job.write(context.Background()); err == nil {
		t.Error("it followed a link")
	}
}

// Without the helper's own folder there is nobody to answer; the question is
// taken away all the same, or the job would start for ever.
func TestWriteWithoutTheHelper(t *testing.T) {
	c := newComputer(t)
	must(t, c.job.write(context.Background()))
	must(t, os.WriteFile(path.Join(c.job.places.Asked, "ABCDEFGHIJKLMNOPQRSTUVWXYZ"), nil, 0o600))
	must(t, os.RemoveAll(c.job.places.State))
	if err := c.job.write(context.Background()); err == nil {
		t.Error("no helper, no error")
	}
	if left := names(t, c.job.places.Asked); len(left) != 0 {
		t.Errorf("questions left: %v", left)
	}
}

// What isn't a question is thrown away without an answer, and nothing outside
// the folder is touched.
func TestWriteTakesOnlyQuestions(t *testing.T) {
	c := newComputer(t)
	must(t, c.job.write(context.Background()))
	p := c.job.places
	const good = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	must(t, os.WriteFile(path.Join(p.Asked, good), nil, 0o600))
	must(t, os.WriteFile(path.Join(p.Asked, "abc"), nil, 0o600))
	must(t, os.WriteFile(path.Join(p.Asked, good+"A"), nil, 0o600))
	must(t, os.MkdirAll(path.Join(p.Asked, "folder/deep"), 0o700))
	must(t, os.Symlink(p.State, path.Join(p.Asked, "link")))
	must(t, c.job.write(context.Background()))
	if left := names(t, p.Asked); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
	if got := names(t, p.Answered); len(got) != 1 || got[0] != good {
		t.Errorf("answers: %v", got)
	}
	if _, err := os.Stat(path.Join(p.State, keyhelper.IdentityFile)); err != nil {
		t.Errorf("it followed a link: %v", err)
	}
	about, err := os.Lstat(path.Join(p.Answered, good))
	if err != nil || about.Mode().Perm() != 0o644 {
		t.Errorf("the helper can't read it: %v, %v", about, err)
	}
}

func TestWriteHasLimits(t *testing.T) {
	c := newComputer(t)
	must(t, c.job.write(context.Background()))
	p := c.job.places
	for i := range maxAsks + 1 {
		name := strings.Repeat(string(rune('A'+i%26)), 25) + string(rune('A'+i/26))
		must(t, os.WriteFile(path.Join(p.Asked, name), nil, 0o600))
	}
	must(t, c.job.write(context.Background()))
	if left, answers := len(names(t, p.Asked)), len(names(t, p.Answered)); left != 1 || answers != maxAsks {
		t.Errorf("%d questions left, %d answers", left, answers)
	}
	// Old answers go, new ones stay.
	old, fresh := names(t, p.Answered)[0], names(t, p.Answered)[1]
	past := time.Now().Add(-2 * keptFor)
	must(t, os.Chtimes(path.Join(p.Answered, old), past, past))
	c.job.tidy(time.Now())
	if left := strings.Join(names(t, p.Answered), " "); strings.Contains(left, old) || !strings.Contains(left, fresh) {
		t.Errorf("kept: %s", left)
	}
	for i := range maxAnswers + 5 {
		must(t, os.WriteFile(path.Join(p.Answered, fmt.Sprintf(".%d", i)), nil, 0o600))
	}
	c.job.tidy(time.Now())
	if n := len(names(t, p.Answered)); n > maxAnswers {
		t.Errorf("%d answers kept", n)
	}
}

func TestWriteIsRootsJob(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("this is root")
	}
	if err := Write(); err == nil || !strings.Contains(err.Error(), "only root") {
		t.Errorf("it answered without being root: %v", err)
	}
}

func FuzzParseFact(f *testing.F) {
	f.Add([]byte(`{"name":"A","admin":"no"}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		if got, err := parseFact(body, "A"); err != nil && got != unknown {
			t.Errorf("%s with an error", got)
		}
	})
}

func FuzzParseAllowed(f *testing.F) {
	f.Add("1000\n")
	f.Fuzz(func(t *testing.T, body string) {
		if uid, err := parseAllowed(body); err == nil && number(uid)+"\n" != body {
			t.Errorf("%q read as %d", body, uid)
		}
	})
}
