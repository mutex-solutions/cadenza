package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/filelock"
)

const (
	commandTime = 2 * time.Minute // for the service manager, all in all
	maxUID      = 1<<32 - 2
)

// manager is the system's service manager.
type manager interface {
	// stop returns nil only when nothing of the helper runs. With all it also
	// stops root's job.
	stop(ctx context.Context, all bool) error
	// letIn says who may open the socket, from the next start on.
	letIn(uid uint32) error
	// start starts everything, also after the computer starts again.
	start(ctx context.Context) error
	// forget takes the helper's files away from the manager.
	forget(ctx context.Context) error
}

// helper is the installed helper. root is who owns its files: 0, but for tests.
type helper struct {
	places  keyhelper.Places
	program string // this one
	root    uint32
	euid    int
	manager manager
	byName  func(string) (*user.User, error)
	byID    func(string) (*user.User, error)
}

func installed() (helper, error) {
	places, ok := keyhelper.PlacesOn(runtime.GOOS)
	if !ok {
		return helper{}, errors.New("the key helper doesn't run on this system")
	}
	program, err := os.Executable()
	if err != nil {
		return helper{}, err
	}
	var m manager = systemd{places: places, run: run, dirs: []string{"/etc/systemd/system", "/usr/local/lib/systemd/system", "/usr/lib/systemd/system"}}
	if runtime.GOOS == "darwin" {
		m = launchd{places: places, run: run, dir: "/Library/LaunchDaemons"}
	}
	return helper{places: places, program: program, euid: os.Geteuid(), manager: m, byName: user.Lookup, byID: user.LookupId}, nil
}

// Allow lets the programs of one user, and of no other, ask the helper for a
// key, and starts it. The helper keeps who it is.
func Allow(name string) error {
	h, err := installed()
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(context.Background(), commandTime)
	defer stop()
	return h.allow(ctx, name)
}

// Allowed is the user whose programs may ask.
func Allowed() (name string, uid uint32, err error) {
	h, err := installed()
	if err != nil {
		return "", 0, err
	}
	return h.allowed()
}

// Reset makes the helper forget its key, its server and its warning. It makes
// a new key when it starts, and has to be paired again.
func Reset() error {
	h, err := installed()
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(context.Background(), commandTime)
	defer stop()
	return h.reset(ctx)
}

// Remove ends every use of a key and deletes the helper, this program too.
func Remove(ctx context.Context) error {
	h, err := installed()
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(ctx, commandTime)
	defer stop()
	return h.remove(ctx)
}

func (h helper) allow(ctx context.Context, name string) error {
	release, err := h.begin()
	if err != nil {
		return err
	}
	defer release()
	u, err := h.byName(name)
	if err != nil {
		return fmt.Errorf("no user %q: %w", name, err)
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil || uid > maxUID {
		return fmt.Errorf("the user %q has no number the helper can keep", name)
	}
	about, err := os.Lstat(h.places.State)
	if err != nil {
		return fmt.Errorf("the helper isn't installed: %w", err)
	}
	if own, known := owner(about); !known || own == uint32(uid) {
		return fmt.Errorf("the helper runs as %q: its keys would be open to that user's programs", name)
	}
	if err := h.manager.stop(ctx, false); err != nil {
		return err
	}
	if err := put(h.places.Allowed, strconv.FormatUint(uid, 10)+"\n"); err != nil {
		return err
	}
	if err := h.manager.letIn(uint32(uid)); err != nil {
		return err
	}
	return h.manager.start(ctx)
}

func (h helper) allowed() (string, uint32, error) {
	about, err := os.Lstat(h.places.Allowed)
	if err != nil {
		return "", 0, err
	}
	if own, known := owner(about); !known || own != h.root || !about.Mode().IsRegular() || about.Mode()&0o022 != 0 || about.Size() > 16 {
		return "", 0, fmt.Errorf("%s has to be a file only root can write", h.places.Allowed)
	}
	body, err := os.ReadFile(h.places.Allowed)
	if err != nil {
		return "", 0, err
	}
	uid, err := parseAllowed(string(body))
	if err != nil {
		return "", 0, fmt.Errorf("%s: %w", h.places.Allowed, err)
	}
	u, err := h.byID(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return "", 0, err
	}
	return u.Username, uid, nil
}

// parseAllowed reads a number and a line break, in the one way it is written.
func parseAllowed(body string) (uint32, error) {
	uid, err := strconv.ParseUint(strings.TrimSuffix(body, "\n"), 10, 32)
	if err != nil || uid > maxUID || strconv.FormatUint(uid, 10)+"\n" != body {
		return 0, errors.New("not the number of a user")
	}
	return uint32(uid), nil
}

func (h helper) reset(ctx context.Context) error {
	release, err := h.begin()
	if err != nil {
		return err
	}
	defer release()
	if err := h.manager.stop(ctx, false); err != nil {
		return err
	}
	// The key goes first and the warning last: a key never outlives its warning.
	for _, name := range []string{keyhelper.IdentityFile, keyhelper.PairingFile, keyhelper.AdminFile} {
		if err := drop(path.Join(h.places.State, name)); err != nil {
			return err
		}
	}
	if _, _, err := h.allowed(); errors.Is(err, fs.ErrNotExist) {
		return nil // nobody may ask yet, so nothing listens
	} else if err != nil {
		return err
	}
	return h.manager.start(ctx)
}

func (h helper) remove(ctx context.Context) error {
	release, err := h.begin()
	if err != nil {
		return err
	}
	defer release()
	if err := h.manager.stop(ctx, true); err != nil {
		return err
	}
	// From here on nothing runs, and one failure doesn't keep the rest.
	return errors.Join(
		drop(path.Join(h.places.State, keyhelper.IdentityFile)),
		os.RemoveAll(h.places.State),
		h.manager.forget(ctx),
		os.RemoveAll(path.Dir(h.places.Socket)),
		os.RemoveAll(path.Dir(h.places.Allowed)),
		os.Remove(h.program))
}

// begin lets one command of root at a time through. The lock lies in root's
// folder and nobody else can open it, or a program could hold it for ever.
func (h helper) begin() (release func(), err error) {
	if h.euid != 0 {
		return nil, errors.New("only root can do this")
	}
	dir := path.Dir(h.places.Allowed)
	if err := folder(dir); err != nil {
		return nil, err
	}
	lock, err := filelock.Try(path.Join(dir, "lock"))
	if errors.Is(err, filelock.ErrLocked) {
		return nil, errors.New("another command is changing the helper; try again when it is done")
	}
	if err != nil {
		return nil, err
	}
	return func() { lock.Close() }, nil
}
