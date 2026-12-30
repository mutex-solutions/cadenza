//go:build linux || darwin

package keyfill

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Browsers write what is typed into a page to files in their profile's folder.
// cadenza makes such a folder itself, in one of its own, and removes it once
// the browser has ended. It removes nothing else: a folder that somebody names
// is used and stays.
const (
	profilesFolder = "browsers"
	madeSuffix     = ".made" // beside each folder: which one was made under its name
)

var profileName = regexp.MustCompile(`^[0-9a-f]{32}$`)

// unusedFor is how long a new folder waits for its browser.
const unusedFor = time.Hour

// made is the folder itself, whatever it is called.
type made struct{ dev, ino uint64 }

func madeOf(st *unix.Stat_t) made { return made{uint64(st.Dev), st.Ino} } //nolint:gosec,unconvert,nolintlint // signed on macOS

// Profile is a folder that cadenza made, held open: what is held is what is
// emptied, wherever it was moved.
type Profile struct {
	home, folder, record *os.File
	name, port, browser  string
	is                   made
	held                 map[made]int // one handle per file
	listed               int          // names seen at the start, including hard links
	unclear              bool         // not all of them could be held
}

// NewProfile makes a folder for the profile of a new browser, below state.
func NewProfile(state string) (string, error) {
	home, err := profiles(state, true)
	if err != nil {
		return "", err
	}
	defer home.Close()
	var id [16]byte
	rand.Read(id[:])
	name := hex.EncodeToString(id[:])
	if err := unix.Mkdirat(fd(home), name, 0o700); err != nil {
		return "", err
	}
	folder, is, err := openFolder(home, name)
	if err != nil {
		return "", err
	}
	defer folder.Close()
	n, err := unix.Openat(fd(home), name+madeSuffix, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return "", err
	}
	record := os.NewFile(uintptr(n), name+madeSuffix)
	_, err = fmt.Fprintf(record, "%d %d\n", is.dev, is.ino)
	return filepath.Join(state, profilesFolder, name), errors.Join(err, record.Close())
}

// profiles opens the folder of the folders. It has to be this user's alone.
func profiles(state string, create bool) (*os.File, error) {
	top, err := os.Open(state)
	if err != nil {
		return nil, err
	}
	defer top.Close()
	if create {
		if err := unix.Mkdirat(fd(top), profilesFolder, 0o700); err != nil && !errors.Is(err, unix.EEXIST) {
			return nil, err
		}
	}
	home, _, err := openFolder(top, profilesFolder)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd(home), &st); err != nil || int(st.Uid) != os.Getuid() || st.Mode&0o077 != 0 {
		_ = home.Close()
		return nil, errors.New("the folder for browsers belongs to others too")
	}
	return home, nil
}

func fd(f *os.File) int { return int(f.Fd()) }

// openFolder opens a folder in another one, never through a link.
func openFolder(in *os.File, name string) (*os.File, made, error) {
	n, err := unix.Openat(fd(in), name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, made{}, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(n, &st); err != nil {
		_ = unix.Close(n)
		return nil, made{}, err
	}
	return os.NewFile(uintptr(n), name), madeOf(&st), nil
}

// OpenProfile gives the port of the browser that runs with dir, "" if none
// does. The profile is nil unless NewProfile made this very folder.
func OpenProfile(state, dir string) (port string, p *Profile) {
	folder, err := os.OpenFile(dir, os.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		return "", nil
	}
	defer folder.Close()
	info, err := folder.Stat()
	if err != nil || !info.IsDir() {
		return "", nil
	}
	clean := filepath.Clean(dir)
	if filepath.Dir(clean) == filepath.Join(state, profilesFolder) {
		if p = openProfile(state, filepath.Base(clean)); p != nil {
			held, e := p.folder.Stat()
			if e == nil && os.SameFile(info, held) && unix.Flock(fd(p.record), unix.LOCK_SH|unix.LOCK_NB) == nil {
				if p.port, p.browser = portOf(p.folder); p.browser != "" {
					if p.unclear = !p.list(p.folder, 0); p.unclear {
						p.letGo()
					}
					return p.port, p
				}
			}
			p.Close()
		}
	}
	port, _ = portOf(folder)
	return port, nil
}

func openProfile(state, name string) *Profile {
	home, err := profiles(state, false)
	if err != nil {
		return nil
	}
	p := &Profile{home: home, name: name}
	if !profileName.MatchString(name) || !p.open() {
		p.Close()
		return nil
	}
	return p
}

// open holds the folder if it is the one its record names.
func (p *Profile) open() bool {
	n, err := unix.Openat(fd(p.home), p.name+madeSuffix, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	p.record = os.NewFile(uintptr(n), p.name+madeSuffix)
	var was made
	if _, err := fmt.Fscanf(io.LimitReader(p.record, 100), "%d %d\n", &was.dev, &was.ino); err != nil {
		return false
	}
	p.folder, p.is, err = openFolder(p.home, p.name)
	return err == nil && p.is == was
}

// Close lets go of the folder and leaves it where it is.
func (p *Profile) Close() {
	p.letGo()
	for _, f := range []*os.File{p.home, p.folder, p.record} {
		if f != nil {
			_ = f.Close()
		}
	}
}

// portOf reads what a browser writes into its folder: its port and its name.
func portOf(folder *os.File) (port, browser string) {
	n, err := unix.Openat(fd(folder), "DevToolsActivePort", unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", ""
	}
	f := os.NewFile(uintptr(n), "DevToolsActivePort")
	defer f.Close()
	text, err := io.ReadAll(io.LimitReader(f, 200))
	if err != nil {
		return "", ""
	}
	port, browser, _ = strings.Cut(string(text), "\n")
	if port = strings.TrimSpace(port); !isPort(port) {
		return "", ""
	}
	return port, strings.TrimSpace(browser)
}

// InUse asks the browser itself whether it is the one that wrote its name into
// this folder. An old or copied file names another one.
func (p *Profile) InUse(ctx context.Context) bool {
	used, _ := p.inUse(ctx)
	return used
}

// inUse also says whether that is known: a browser that is busy or stopped may
// not answer, and still has its folder.
func (p *Profile) inUse(ctx context.Context) (used, known bool) {
	var browser struct{ WebSocketDebuggerURL string }
	if err := ask(ctx, "127.0.0.1:"+p.port, "/json/version", &browser); err != nil {
		return false, errors.Is(err, errOther)
	}
	u, err := url.Parse(browser.WebSocketDebuggerURL)
	return err == nil && u.Path == p.browser, true
}

// RemoveAfter waits for the browser to end, for a day at most, and removes its
// folder. pause waits, or says that it is over. It is false if something of
// the folder may still be there.
func (p *Profile) RemoveAfter(ctx context.Context, pause func(context.Context, time.Duration) error) (gone bool) {
	defer p.Close()
	for waited := time.Duration(0); !p.ended(); waited += time.Second {
		if waited >= 24*time.Hour || pause(ctx, time.Second) != nil {
			return false
		}
	}
	// A browser that is ending still writes for a moment. Its folder stays for
	// that long, so that it makes no other one in its place.
	for range 4 {
		if pause(ctx, time.Second) != nil {
			break
		}
		_ = p.empty()
	}
	_ = pause(ctx, time.Second)
	return p.remove()
}

// empty removes what is in the folder, through the folder that is held.
func (p *Profile) empty() error { return p.emptyFolder(p.folder, 0) }

// remove takes the folder away too, if it still has its name. Only its own look
// counts: what an ending browser wrote or removed during an earlier one is gone
// by now, or is found again.
func (p *Profile) remove() bool {
	err := p.empty()
	var st unix.Stat_t
	named := unix.Fstatat(fd(p.home), p.name, &st, unix.AT_SYMLINK_NOFOLLOW)
	if named == nil {
		if madeOf(&st) != p.is {
			return false
		}
		named = unix.Unlinkat(fd(p.home), p.name, unix.AT_REMOVEDIR)
	}
	if errors.Is(named, unix.ENOENT) && p.removed() {
		return !p.unclear && !p.left() // another helper that filled this browser was faster
	}
	if named != nil {
		return false
	}
	_ = unix.Unlinkat(fd(p.home), p.name+madeSuffix, 0)
	return err == nil && !p.unclear && !p.left()
}

// removed reports that the folder itself is gone, not only moved from its name:
// nothing can be made in it any more. A Mac doesn't count its names.
func (p *Profile) removed() bool {
	const probe = "cadenza-probe"
	err := unix.Mkdirat(fd(p.folder), probe, 0o700)
	if err == nil {
		_ = unix.Unlinkat(fd(p.folder), probe, unix.AT_REMOVEDIR)
	}
	return errors.Is(err, unix.ENOENT)
}

// maxDepth is more than a browser's folders have.
const maxDepth = 100

// emptyFolder removes all it can and gives the first error. It follows no
// link and enters nothing that lies on another device.
func (p *Profile) emptyFolder(folder *os.File, depth int) (first error) {
	failed := func(err error) {
		if err != nil && first == nil && !errors.Is(err, unix.ENOENT) { // the browser itself was faster
			first = err
		}
	}
	if depth > maxDepth {
		return unix.ELOOP
	}
	if err := folder.Chmod(0o700); err != nil {
		return err
	}
	list, _, err := openFolder(folder, ".") // the held one may have been read before
	if err != nil {
		return err
	}
	names, err := list.Readdirnames(-1)
	_ = list.Close()
	failed(err)
	for _, name := range names {
		var st unix.Stat_t
		if err := unix.Fstatat(fd(folder), name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			failed(err)
			continue
		}
		if st.Mode&unix.S_IFMT != unix.S_IFDIR {
			if st.Nlink > 1 && p.hold(folder, name, madeOf(&st)) != nil { // its other name may be outside
				p.unclear = true
			}
			failed(unix.Unlinkat(fd(folder), name, 0))
			continue
		}
		inside, is, err := enterFolder(folder, name)
		if err != nil {
			failed(err)
			continue
		}
		if is != madeOf(&st) || is.dev != p.is.dev {
			_ = inside.Close()
			failed(unix.EXDEV)
			continue
		}
		failed(p.emptyFolder(inside, depth+1))
		_ = inside.Close()
		failed(unix.Unlinkat(fd(folder), name, unix.AT_REMOVEDIR))
	}
	return first
}

// ended is true only when nobody listens any more, not when nobody answers.
func (p *Profile) ended() bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+p.port, time.Second)
	if err == nil {
		_ = c.Close()
	}
	return errors.Is(err, syscall.ECONNREFUSED)
}

// SweepProfiles removes the folders that a helper which was ended left behind:
// no helper uses them, and their browser has ended. One of which that can't be
// told stays for the next time.
func SweepProfiles(ctx context.Context, state string) bool {
	home, err := profiles(state, false)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	defer home.Close()
	list, _, err := openFolder(home, ".")
	if err != nil {
		return false
	}
	defer list.Close()
	names, err := list.Readdirnames(-1)
	ok := err == nil
	for _, name := range names {
		if name, is := strings.CutSuffix(name, madeSuffix); is {
			if p := openProfile(state, name); p != nil {
				ok = p.sweep(ctx) && ok
				p.Close()
			} else {
				ok = false
			}
		}
	}
	return ok
}

func (p *Profile) sweep(ctx context.Context) bool {
	if err := unix.Flock(fd(p.record), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return errors.Is(err, unix.EWOULDBLOCK) // a helper waits for its browser
	}
	if p.port, p.browser = portOf(p.folder); p.browser == "" {
		if info, err := p.record.Stat(); err != nil || time.Since(info.ModTime()) < unusedFor {
			return err == nil // its browser is about to start
		}
	} else if !p.ended() {
		if used, known := p.inUse(ctx); used || !known {
			return known
		}
	}
	return p.remove()
}
