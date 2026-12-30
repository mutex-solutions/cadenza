package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// downloadBase is the name a file called name is saved under on the system
// goos.
func downloadBase(goos, name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == ".." || name == "/" || name == "" {
		return "file"
	}
	if goos == "windows" {
		return windowsName(name)
	}
	return name
}

// windowsDevice matches the names that mean a device on Windows, also with an
// ending.
var windowsDevice = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|(com|lpt)[0-9¹²³]) *([.:]|$)`)

// windowsName is the nearest name to name that Windows gives a file: other
// systems allow more, and a file from there would not be saved at all.
func windowsName(name string) string {
	name = strings.TrimRight(name, ". ")
	if name == "" {
		return "file"
	}
	if windowsDevice.MatchString(name) {
		name = "_" + name
	}
	return strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
}

func numberedDownload(base string, n int) string {
	if n == 1 {
		return base
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	suffix := fmt.Sprintf("-%d", n)
	const maxName = 255
	if len(ext)+len(suffix) >= maxName {
		stem, ext = base, ""
	}
	return kernel.ClipBytes(stem, maxName-len(suffix)-len(ext)) + suffix + ext
}

type downloaded struct {
	path    string
	created bool // false when a file already there had the same bytes
}

// downloadDest tries the original name and each occupied number. Before
// filling a gap, look for a copy beyond it, even if the original is gone.
func downloadDest(dir, base, tmp string, size int64) (downloaded, error) {
	return downloadPublisher{os.Link, os.Rename, tryDownloadLock}.save(dir, base, tmp, size)
}

type downloadPublisher struct {
	link, rename func(string, string) error
	tryLock      func(string) (*os.File, error)
}

func (p downloadPublisher) save(dir, base, tmp string, size int64) (downloaded, error) {
	// An empty file may be a reservation rather than a finished download.
	if size != 0 {
		dst, err := chooseDownload(dir, base, tmp, size, p.linkFile)
		if !errors.Is(err, errNoLink) {
			return dst, err
		}
	}
	const downloadLockWait = apiCallTimeout
	unlock, err := waitForFileLock(nil, downloadLockWait, func() (*os.File, error) { return p.tryLock(dir) })
	if err != nil {
		return downloaded{}, err
	}
	defer unlock()
	// A reservation we passed may now contain our bytes. Start again at base.
	return chooseDownload(dir, base, tmp, size, p.publish)
}

var errNoLink = errors.New("cannot link download")

func chooseDownload(dir, base, tmp string, size int64, publish func(string, string) error) (downloaded, error) {
	for n := 1; ; {
		dst := filepath.Join(dir, numberedDownload(base, n))
		info, err := os.Lstat(dst)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return downloaded{}, kernel.Internal(nil, "refusing to replace symlink %s", dst)
			}
			if sameDownload(tmp, dst, size, info) {
				return downloaded{path: dst}, nil
			}
			n++
			continue
		}
		if !os.IsNotExist(err) {
			return downloaded{}, err
		}
		if match := laterDownload(dir, base, tmp, size, n); match != "" {
			return downloaded{path: match}, nil
		}
		err = publish(tmp, dst)
		if os.IsExist(err) {
			// Another command took this name. Check its contents.
			continue
		}
		if err != nil {
			return downloaded{}, err
		}
		return downloaded{path: dst, created: true}, nil
	}
}

func laterDownload(dir, base, tmp string, size int64, gap int) string {
	// If listing is unavailable, we can still reserve a free name.
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		name := entry.Name()
		stem := strings.TrimSuffix(name, filepath.Ext(base))
		n, err := strconv.Atoi(stem[strings.LastIndexByte(stem, '-')+1:])
		if err != nil || n <= gap || numberedDownload(base, n) != name {
			continue
		}
		dst := filepath.Join(dir, name)
		if info, err := entry.Info(); err == nil && sameDownload(tmp, dst, size, info) {
			return dst
		}
	}
	return ""
}

func sameDownload(tmp, dst string, size int64, info os.FileInfo) bool {
	if !info.Mode().IsRegular() || info.Size() != size {
		return false
	}
	existing, err := os.Open(dst)
	if err != nil {
		return false
	}
	defer existing.Close()
	if opened, err := existing.Stat(); err != nil || !os.SameFile(info, opened) {
		return false
	}
	incoming, err := os.Open(tmp)
	if err != nil {
		return false
	}
	defer incoming.Close()
	var a, b [32 * 1024]byte
	for size > 0 {
		n := min(size, int64(len(a)))
		if _, err := io.ReadFull(incoming, a[:n]); err != nil {
			return false
		}
		if _, err := io.ReadFull(existing, b[:n]); err != nil || !bytes.Equal(a[:n], b[:n]) {
			return false
		}
		size -= n
	}
	_, err = existing.Read(a[:1])
	return errors.Is(err, io.EOF)
}

// Publish complete bytes at once. On filesystems without hard links,
// reserve the name exclusively before renaming as before.
func (p downloadPublisher) linkFile(tmp, dst string) error {
	if err := p.link(tmp, dst); err == nil || os.IsExist(err) {
		return err
	}
	return errNoLink
}

func (p downloadPublisher) publish(tmp, dst string) error {
	if err := p.linkFile(tmp, dst); !errors.Is(err, errNoLink) {
		return err
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = f.Close(); err == nil {
		err = p.rename(tmp, dst)
	}
	if err != nil {
		os.Remove(dst)
	}
	return err
}
