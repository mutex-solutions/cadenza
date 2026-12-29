package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/transfer"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// prepared is a local file converted and ready to upload.
type prepared struct {
	*prepare.Prepared
	path string // as the agent wrote it
}

// ref names the uploaded file, with its preview.
func (p prepared) ref() media.FileRef {
	ref := p.File
	if p.Preview != nil {
		ref.PreviewSHA256 = p.Preview.File.SHA256
	}
	return ref
}

// slotRefs are the references that go into a template's data, by path. They
// say how big a picture is only where the server knows that: one from before
// refuses the whole post for it.
func (c *client) slotRefs(ctx context.Context, paths []string, byPath map[string]prepared) (map[string]media.FileRef, error) {
	refs, sized := map[string]media.FileRef{}, false
	for _, p := range paths {
		refs[p] = byPath[p].ref()
		sized = sized || refs[p].Width > 0
	}
	if !sized {
		return refs, nil
	}
	v, err := c.version(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(v.Features, spec.FeaturePictureSizes) {
		for p, ref := range refs {
			ref.Width, ref.Height = 0, 0
			refs[p] = ref
		}
	}
	return refs, nil
}

// knownAlt is a post's data as the server knows it: one from before pictures
// had descriptions refuses the whole post for them, so they are left out.
func (c *client) knownAlt(ctx context.Context, def template.Definition, data json.RawMessage, warnings []string) (json.RawMessage, []string, error) {
	without, had, err := def.WithoutAlt(data)
	if err != nil || !had {
		return data, warnings, err
	}
	v, err := c.version(ctx)
	if err != nil {
		return nil, nil, err
	}
	if slices.Contains(v.Features, spec.FeaturePictureAlt) {
		return data, warnings, nil
	}
	return without, append(warnings, `this server is from before pictures had descriptions: "alt" was left out`), nil
}

// abs resolves an agent-given path against the working directory.
func (a *App) abs(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(a.Cwd, p)
}

// keepSharp asks the server, at most once, whether the account keeps PNG
// pictures without loss. A server from before that choice makes them smaller.
func (c *client) keepSharp() func(context.Context) (bool, error) {
	var asked, sharp bool
	return func(ctx context.Context) (bool, error) {
		if asked {
			return sharp, nil
		}
		var out spec.Pictures
		if err := c.call(ctx, "pictures", nil, nil, nil, &out); err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return false, err
		}
		asked, sharp = true, out.KeepSharp
		return sharp, nil
	}
}

// prepareFiles converts each file as the client's account wants it. The
// caller must call cleanup when done.
func (a *App) prepareFiles(ctx context.Context, c *client, paths []string) (out []prepared, warnings []string, cleanup func(), err error) {
	cleanup = func() {
		for _, p := range out {
			removeTemp(a.errText(), p)
		}
	}
	opts := prepare.Options{TempDir: os.TempDir(), AllowFFmpeg: true, KeepSharp: c.keepSharp()}
	for _, p := range paths {
		pp, err := prepare.File(ctx, a.abs(p), opts)
		if err != nil {
			cleanup()
			return nil, nil, func() {}, err
		}
		out = append(out, prepared{Prepared: pp, path: p})
		for _, w := range pp.Warnings {
			// Each starts with the file's name; two files may share one.
			if rest, ok := strings.CutPrefix(w, filepath.Base(a.abs(p))); ok {
				w = p + rest
			}
			warnings = append(warnings, w)
		}
	}
	return out, warnings, cleanup, nil
}

type cleaner interface{ Cleanup() error }

// removeTemp removes c's temporary files. Failing to is not worth failing
// the command over, but the agent is told, so the files aren't silently left.
func removeTemp(stderr io.Writer, c cleaner) {
	if err := c.Cleanup(); err != nil {
		fmt.Fprintf(stderr, "cadenza: could not remove temporary files: %s\n", inside(err.Error()))
	}
}

// upload sends every prepared file (and preview) that the server does not
// have yet straight to storage with signed links, and says how many it sent.
func (c *client) upload(ctx context.Context, files []prepared) (int, error) {
	var refs []media.FileRef
	bodies := map[string]func() (io.ReadCloser, error){}
	for _, f := range files {
		if f.Inline {
			continue
		}
		refs = append(refs, f.File)
		bodies[f.File.SHA256] = f.Open
		if f.Preview != nil {
			refs = append(refs, f.Preview.File)
			data := f.Preview.Data
			bodies[f.Preview.File.SHA256] = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(string(data))), nil }
		}
	}
	if len(refs) == 0 {
		return 0, nil
	}
	var resp spec.UploadResponse
	if err := c.call(ctx, "upload", nil, nil, spec.UploadRequest{Files: refs}, &resp); err != nil {
		return 0, err
	}
	sizes := map[string]int64{}
	for _, r := range refs {
		sizes[r.SHA256] = r.Size
	}
	for _, up := range resp.Uploads {
		if err := c.checkFileLink(ctx, up.URL); err != nil {
			return 0, err // before any file is sent
		}
	}
	for _, up := range resp.Uploads {
		open, ok := bodies[up.SHA256]
		if !ok {
			return 0, kernel.Internal(nil, "server asked for an unknown file %s", up.SHA256)
		}
		if err := c.put(ctx, up, open, sizes[up.SHA256]); err != nil {
			return 0, err
		}
	}
	return len(resp.Uploads), nil
}

// uploadRounds is how often a post's files are uploaded again when the server
// can't tell that they were.
const uploadRounds = 4

// postFiles sends the post. When another agent uploaded one of its files at the
// same moment, the server no longer sees who sent this one's: the files are
// then uploaded once more, and the post is sent again.
func (c *client) postFiles(ctx context.Context, in spec.ShowInput, out *spec.ShowOutput) error {
	err := c.call(ctx, "post", nil, nil, in, out)
	for range uploadRounds {
		var ke *kernel.Error
		if !errors.As(err, &ke) || ke.Reason != kernel.ReasonNotUploaded {
			return err
		}
		sent, uerr := c.upload(ctx, c.sent)
		if uerr != nil {
			return uerr
		}
		if sent == 0 {
			return err // the file it misses isn't one of these
		}
		err = c.call(ctx, "post", nil, nil, in, out)
	}
	return err
}

// File links can name the server itself or a separate object store.
func fileRequest(ctx context.Context, method, link string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, link, body)
	if err != nil {
		return nil, err
	}
	if req.URL.Hostname() == "" || req.URL.User != nil || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
		return nil, kernel.Invalid("file storage needs an HTTP or HTTPS address without credentials")
	}
	return req, nil
}

const (
	// uploadIdle is how long an upload may move no byte: as long as the server waits.
	uploadIdle = 2 * time.Minute
	// inFlight is how much of a file the network may still hold once all of it
	// was handed over, and slowLink the bytes a second it then goes at.
	inFlight = 4 << 20
	slowLink = 16 << 10
)

// uploadAnswer is how long to wait for the answer once all of a file was
// handed over.
func uploadAnswer(size int64) time.Duration {
	return uploadIdle + time.Duration(min(size, inFlight)/slowLink)*time.Second
}

// cutOff reports whether storage refused an upload because it stopped
// arriving: in a server's words, now and before 0.3.23, or in S3's.
func cutOff(status int, answer string) bool {
	return status == http.StatusRequestTimeout || status == http.StatusBadRequest &&
		(strings.Contains(answer, "too slow or was lost") || strings.Contains(answer, "reading upload failed") || strings.Contains(answer, "<Code>RequestTimeout</Code>"))
}

func errCutOff(err error) error {
	return &kernel.Error{Kind: kernel.KindUnavailable, Msg: "the connection was too slow or was lost", Fix: "retry the command (it is safe to retry)", Err: err}
}

// unstored is the error of an upload that got no answer after sent bytes.
func unstored(err error, sent int64) error {
	if sent > 0 {
		return errCutOff(err)
	}
	return &kernel.Error{Kind: kernel.KindUnavailable, Msg: "file storage is unreachable", Fix: "check the network; retry the command (it is safe to retry)", Err: err}
}

// moved counts what an upload handed to the network.
type moved struct {
	io.Reader
	n atomic.Int64
}

func (m *moved) Read(p []byte) (int, error) {
	n, err := m.Reader.Read(p)
	m.n.Add(int64(n))
	return n, err
}

// put uploads one file, retrying twice on network errors and 5xx answers.
func (c *client) put(ctx context.Context, up spec.Upload, open func() (io.ReadCloser, error), size int64) error {
	if up.Method != "" && up.Method != http.MethodPut {
		return kernel.Invalid("file storage needs a PUT upload link")
	}
	var last error
	for attempt := range 3 {
		if attempt > 0 {
			if err := c.a.sleep(ctx, time.Duration(attempt)*time.Second); err != nil {
				return err
			}
		}
		body, err := open()
		if err != nil {
			return err
		}
		sent := &moved{Reader: body}
		req, err := fileRequest(ctx, http.MethodPut, up.URL, sent)
		if err != nil {
			body.Close()
			return kernel.Internal(err, "bad upload link")
		}
		req.ContentLength = size
		for k, v := range up.Headers {
			req.Header.Set(k, v)
		}
		res, err := (transfer.Client{Base: c.a.HTTP, Idle: uploadIdle, Answer: uploadAnswer(size)}).Do(req)
		body.Close()
		if err != nil {
			last = unstored(err, sent.n.Load())
			continue
		}
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		res.Body.Close()
		switch {
		case res.StatusCode < 300:
			return nil
		case res.StatusCode >= 500:
			last = kernel.Unavailable("file storage answered %d", res.StatusCode)
		case cutOff(res.StatusCode, string(msg)):
			return errCutOff(nil)
		default:
			return kernel.Invalid("file storage refused the upload (%d): %s", res.StatusCode, strings.TrimSpace(string(msg))).
				WithFix("retry the command; if it keeps failing, check the server's storage settings")
		}
	}
	return last
}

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

// downloadDest is dir/name with a safe base name, refusing to replace a
// symlink at the destination.
func downloadDest(dir, name string) (string, string, error) {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == ".." || name == "/" || name == "" {
		name = "file"
	}
	dst := filepath.Join(dir, name)
	if fi, err := os.Lstat(dst); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return "", "", kernel.Internal(nil, "refusing to replace symlink %s", dst)
	}
	return dst, name, nil
}

// maxFileDownload is the largest file a server stores (a video), so a
// hostile or broken server cannot fill the disk through a signed link.
const maxFileDownload = media.MaxVideoBytes

// download saves a file from a signed link to dir/name and returns the path.
// Commands call client.download, which checks where the link points first.
func (a *App) download(ctx context.Context, url, dir, name string) (string, error) {
	return a.downloadCapped(ctx, url, dir, name, maxFileDownload)
}

func (a *App) downloadCapped(ctx context.Context, url, dir, name string, limit int64) (string, error) {
	if err := ensureDirNoSymlinks(a.Cwd, dir); err != nil {
		return "", err
	}
	dst, name, err := downloadDest(dir, name)
	if err != nil {
		return "", err
	}
	req, err := fileRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	res, err := (transfer.Client{Base: a.HTTP, Idle: transfer.Idle}).Do(req)
	if err != nil {
		return "", &kernel.Error{Kind: kernel.KindUnavailable, Msg: "file storage is unreachable", Err: err}
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return "", kernel.Unavailable("downloading %s failed: %d", name, res.StatusCode)
	}
	if res.ContentLength > limit {
		return "", errTooBig(name, limit)
	}
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, classifiedReader{r: io.LimitReader(res.Body, limit+1)})
	if err != nil {
		tmp.Close()
		var br bodyReadError
		if errors.As(err, &br) {
			return "", &kernel.Error{Kind: kernel.KindUnavailable, Msg: fmt.Sprintf("downloading %s failed", name),
				Fix: "check the network; retry the command (it is safe to retry)", Err: br.err}
		}
		return "", fmt.Errorf("download %s: %w", name, err)
	}
	if n > limit {
		tmp.Close()
		return "", errTooBig(name, limit)
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(a.Cwd, dst)
	if err != nil {
		return dst, nil
	}
	return rel, nil
}

func errTooBig(name string, limit int64) error {
	return kernel.Invalid("%s is larger than %d MB, more than a server stores; it was not saved", name, limit>>20).
		WithFix("check that the server is the one you meant")
}

// safePathPart reports whether s is one safe directory name under .cadenza:
// server ids are letters, digits, '_' and '-' only. No dots or separators.
func safePathPart(s string) bool {
	return kernel.PlainWord(s)
}

// outputDir is the folder for one server id under .cadenza/<kind>/, kept
// inside that folder even if the server sent an odd id.
func (a *App) outputDir(kind, what, id string) (string, error) {
	if !safePathPart(id) {
		return "", kernel.Internal(nil, "server sent an invalid %s id %q", what, id).
			WithFix("update cadenza; if it keeps failing, ask the server's admin")
	}
	root := filepath.Join(a.Cwd, ".cadenza", kind)
	dir := filepath.Join(root, id)
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", kernel.Internal(nil, "server sent a %s id outside the %s folder: %q", what, kind, id)
	}
	return dir, nil
}

func (a *App) responseDir(id string) (string, error) {
	return a.outputDir("responses", "response", id)
}

func (a *App) artifactDir(id string) (string, error) {
	return a.outputDir("artifacts", "artifact", id)
}

// ensureDirNoSymlinks creates dir under base without following a symlink at
// any step below base, so a repository cannot redirect downloaded files
// elsewhere by shipping a .cadenza link.
func ensureDirNoSymlinks(base, dir string) error {
	if err := os.MkdirAll(base, 0o755); err != nil { //nolint:gosec // the agent's working directory
		return err
	}
	rel, err := filepath.Rel(base, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return kernel.Internal(nil, "refusing to write outside %s", base)
	}
	if rel == "." {
		return nil
	}
	cur := base
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		if err := ensureSafeDirStep(cur); err != nil {
			return err
		}
	}
	return nil
}

// ensureSafeDirStep creates cur if needed, and refuses a symlink or file.
func ensureSafeDirStep(cur string) error {
	fi, err := os.Lstat(cur)
	if os.IsNotExist(err) {
		if err := os.Mkdir(cur, 0o755); err != nil && !os.IsExist(err) { //nolint:gosec // the agent's own output folder
			return err
		}
		fi, err = os.Lstat(cur)
	}
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return kernel.Internal(nil, "refusing to write through symlink %s", cur)
	}
	if !fi.IsDir() {
		return kernel.Internal(nil, "%s is not a folder", cur)
	}
	return nil
}
