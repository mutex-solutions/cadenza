// Saving a file from a signed link: only whole, and only where it belongs.

package cli

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/transfer"
)

// bodyReadError marks a failure reading a download's response body, which is
// a storage/network failure, not a local write failure.
type bodyReadError struct{ err error }

func (e bodyReadError) Error() string { return e.err.Error() }
func (e bodyReadError) Unwrap() error { return e.err }

type classifiedReader struct{ r io.Reader }

func (c classifiedReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if err != nil && err != io.EOF {
		return n, bodyReadError{err: err}
	}
	return n, err
}

// maxFileDownload is the largest file a server stores (a video), so a
// hostile or broken server cannot fill the disk through a signed link.
const maxFileDownload = media.MaxVideoBytes

// download saves the file with the SHA-256 sum from a signed link to dir/name
// and returns the path; other bytes are otherBytes, and what was there before
// stays. Without a sum it takes what comes. Commands call client.downloadFile,
// which checks where the link points first.
func (a *App) download(ctx context.Context, url, dir, name, sum string) (downloaded, error) {
	return a.downloadCapped(ctx, url, dir, name, sum, a.maxDownload())
}

func (a *App) maxDownload() int64 { return cmp.Or(a.fileLimit, maxFileDownload) }

func (a *App) downloadCapped(ctx context.Context, url, dir, name, sum string, limit int64) (downloaded, error) {
	if err := ensureDirNoSymlinks(a.Cwd, dir); err != nil {
		return downloaded{}, err
	}
	name = downloadBase(runtime.GOOS, name)
	req, err := fileRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return downloaded{}, err
	}
	res, err := (transfer.Client{Base: a.HTTP, Idle: transfer.Idle}).Do(req)
	if err != nil {
		return downloaded{}, &kernel.Error{Kind: kernel.KindUnavailable, Msg: "file storage is unreachable", Err: err}
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return downloaded{}, kernel.Unavailable("downloading %s failed: %d", name, res.StatusCode)
	}
	if res.ContentLength > limit {
		return downloaded{}, errTooBig(name, res.ContentLength, limit)
	}
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return downloaded{}, err
	}
	defer os.Remove(tmp.Name())
	got := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, got), classifiedReader{r: io.LimitReader(res.Body, limit+1)})
	if err != nil {
		tmp.Close()
		var br bodyReadError
		if errors.As(err, &br) {
			return downloaded{}, &kernel.Error{Kind: kernel.KindUnavailable, Msg: fmt.Sprintf("downloading %s failed", name),
				Fix: "check the network; retry the command (it is safe to retry)", Err: br.err}
		}
		return downloaded{}, fmt.Errorf("download %s: %w", name, err)
	}
	if n > limit {
		tmp.Close()
		return downloaded{}, errTooBig(name, 0, limit)
	}
	if err := tmp.Close(); err != nil {
		return downloaded{}, err
	}
	if err := isFile(got, sum, name, n); err != nil {
		return downloaded{}, err
	}
	dst, err := downloadDest(dir, name, tmp.Name(), n)
	if err != nil {
		return downloaded{}, err
	}
	if rel, err := filepath.Rel(a.Cwd, dst.path); err == nil {
		dst.path = rel
	}
	return dst, nil
}

// isFile refuses the n bytes hashed in got unless sum, if there is one, is theirs.
func isFile(got hash.Hash, sum, name string, n int64) error {
	if sum != "" && hex.EncodeToString(got.Sum(nil)) != sum {
		return &otherBytes{name, n}
	}
	return nil
}

// tooBig says that a file is larger than any that a command saves. That is no
// fault of this computer, and asking again brings the same file again.
type tooBig struct{ err *kernel.Error }

func (e *tooBig) Error() string { return e.err.Error() }
func (e *tooBig) Unwrap() error { return e.err }

func isTooBig(err error) bool {
	_, ok := errors.AsType[*tooBig](err)
	return ok
}

// errTooBig refuses the file name of size bytes, 0 when only its first bytes
// were read.
func errTooBig(name string, size, limit int64) *tooBig {
	most := limit / media.MB
	err := kernel.Invalid("%s is more than %d MB, the most a file can have; it was not saved", name, most)
	if size > 0 {
		err = kernel.Invalid("%s is %d MB, more than the %d MB a file can have; it was not saved", name, (size+media.MB-1)/media.MB, most)
	}
	return &tooBig{err.WithFix("check that the server is the one you meant")}
}
