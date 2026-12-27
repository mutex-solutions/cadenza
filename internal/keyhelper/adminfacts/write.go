package adminfacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"runtime"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	jobTime    = 2500 * time.Millisecond // an answer after patience helps nobody
	maxAsks    = 32                      // in one run; the rest start the next
	maxAnswers = 256                     // kept
	keptFor    = time.Minute             // an answer
)

// question is a name as Check makes it. Nothing else gets an answer.
var question = regexp.MustCompile(`^[A-Z2-7]{26}$`)

// Write is root's job. It makes the two folders, takes the questions away,
// looks once, and answers them all. Without a question it only makes the
// folders.
func Write() error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	j, ok := newJob(runtime.GOOS, program)
	if !ok {
		return errors.New("the key helper doesn't run on this system")
	}
	if os.Geteuid() != 0 {
		return errors.New("only root can check this computer")
	}
	return j.write(context.Background())
}

func (j job) write(ctx context.Context) error {
	ctx, stop := context.WithTimeout(ctx, jobTime)
	defer stop()
	if err := j.folders(); err != nil {
		_, failed := j.take() // a question left behind would start the job again at once
		return errors.Join(err, failed)
	}
	j.tidy(time.Now())
	asks, failed := j.take()
	if len(asks) == 0 {
		return failed
	}
	admin := j.judge(ctx) // after the questions were taken, so it is news to each
	for _, name := range asks {
		failed = errors.Join(failed, j.answer(name, admin))
	}
	return failed
}

// folders makes the folder both sides use, the one for questions, which only
// the helper can write, and the one for answers, which only root can write.
// The helper's account is the owner of its folder of state.
func (j job) folders() error {
	about, err := os.Lstat(j.places.State)
	if err != nil {
		return fmt.Errorf("the helper isn't installed: %w", err)
	}
	uid, gid, known := owner(about)
	if !known || !about.IsDir() || uid == 0 {
		return fmt.Errorf("%s has to be a folder of the helper's own account", j.places.State)
	}
	root, group := int64(j.root), int64(j.rootGroup)
	return errors.Join(
		folder(path.Dir(j.places.Asked), root, group, 0o755),
		folder(j.places.Asked, int64(uid), int64(gid), 0o700),
		folder(j.places.Answered, root, group, 0o755))
}

func folder(at string, uid, gid int64, mode fs.FileMode) error {
	if err := os.Mkdir(at, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	about, err := os.Lstat(at)
	if err != nil {
		return err
	}
	if !about.IsDir() {
		return fmt.Errorf("%s is not a folder", at)
	}
	if u, g, _ := owner(about); int64(u) != uid || int64(g) != gid {
		if err := os.Lchown(at, int(uid), int(gid)); err != nil {
			return err
		}
	}
	return os.Chmod(at, mode)
}

// take empties the folder of questions and gives the names of the real ones.
// Whatever else lies there goes too, or the job would start again for ever.
func (j job) take() ([]string, error) {
	all, err := entries(j.places.Asked, maxAsks)
	if err != nil {
		return nil, err
	}
	var asks []string
	for _, e := range all {
		if gone := os.RemoveAll(path.Join(j.places.Asked, e.Name())); gone != nil {
			err = errors.Join(err, gone)
			continue
		}
		if question.MatchString(e.Name()) {
			asks = append(asks, e.Name())
		}
	}
	return asks, err
}

// entries are at most limit of a folder's entries.
func entries(dir string, limit int) ([]fs.DirEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	all, err := f.ReadDir(limit)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return all, nil
}

// answer writes under another name first, so that the helper reads all or
// nothing.
func (j job) answer(name string, admin keywire.Admin) error {
	body, err := json.Marshal(fact{Name: name, Admin: admin})
	if err != nil {
		return err
	}
	draft := path.Join(j.places.Answered, "."+name)
	defer os.Remove(draft)
	if err := os.WriteFile(draft, body, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(draft, 0o644); err != nil { //nolint:gosec // the helper has to read it, and it is no secret
		return err
	}
	return os.Rename(draft, path.Join(j.places.Answered, name))
}

// tidy removes the answers that nobody waits for any more.
func (j job) tidy(now time.Time) {
	all, err := os.ReadDir(j.places.Answered)
	if err != nil {
		return
	}
	for i, e := range all {
		about, err := e.Info()
		if err != nil || i >= maxAnswers || now.Sub(about.ModTime()).Abs() > keptFor {
			os.RemoveAll(path.Join(j.places.Answered, e.Name()))
		}
	}
}
