package diskblob

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/diskfull"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// cutOff is what a client reads when its upload stopped arriving. How long an
// upload may take is the listener's rule (connlimit).
const cutOff = "The connection was too slow or was lost. Try again."

// diskIsFull is what it reads when there was no room for the file.
const diskIsFull = "The server's disk is full."

// Handler serves signed links: PUT stores a file, GET and HEAD read one
// (with Range support). Mount it at PathPrefix, e.g.
// mux.Handle(diskblob.PathPrefix, store.Handler()). It answers 403 for a bad
// or expired signature, 400 for bytes that do not match the link, 413 for
// too many bytes, 507 when the disk is full and 404 for a missing file.
func (s *Store) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dir, sha := path.Split(r.URL.Path)
		if !strings.HasSuffix(dir, PathPrefix) || !media.ValidSHA256(sha) {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodPut:
			s.put(w, r, sha)
		case http.MethodGet, http.MethodHead:
			s.get(w, r, sha)
		default:
			w.Header().Set("Allow", "GET, HEAD, PUT")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
}

func (s *Store) put(w http.ResponseWriter, r *http.Request, sha string) {
	_, end := tracework.Start(r.Context(), "storage.transfer")
	defer end()
	l, err := s.parse(r, sha)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != l.typ {
		http.Error(w, "Content-Type must be "+l.typ, http.StatusForbidden)
		return
	}
	if l.size > s.maxBytes || r.ContentLength > l.size {
		http.Error(w, "file is larger than the link allows", http.StatusRequestEntityTooLarge)
		return
	}
	if r.ContentLength >= 0 && r.ContentLength != l.size {
		http.Error(w, "Content-Length does not match the signed size", http.StatusBadRequest)
		return
	}
	// Bytes already stored are read and checked like new ones: the upload
	// is how an account shows it has the file (files.storedNew), so
	// answering 200 unread would hand anyone a file by its hash.
	body := http.MaxBytesReader(w, r.Body, l.size)
	code, msg := s.store(r.Context(), body, sha, l.size, l.upload)
	if code != http.StatusOK {
		http.Error(w, msg, code)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// store streams body to a temp file while hashing it, then moves it into
// place only when the size and SHA-256 match and records uploadID as the
// blob's proof (or drops any proof when uploadID is empty).
func (s *Store) store(ctx context.Context, body io.Reader, sha string, size int64, uploadID string) (int, string) {
	tmp, err := os.CreateTemp(filepath.Join(s.dir, "tmp"), "put-*")
	if err != nil {
		return s.notWritten(ctx, err, "cannot create temp file")
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	h := sha256.New()
	dst := &fileWriter{w: io.MultiWriter(tmp, h)}
	n, err := io.Copy(dst, body)
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		tmp.Close()
		return http.StatusRequestEntityTooLarge, "file is larger than the link allows"
	case dst.failed != nil:
		tmp.Close()
		return s.notWritten(ctx, dst.failed, "writing file failed")
	case err != nil:
		tmp.Close()
		return http.StatusBadRequest, cutOff
	case n != size:
		tmp.Close()
		return http.StatusBadRequest, "upload size does not match the signed size"
	case hex.EncodeToString(h.Sum(nil)) != sha:
		tmp.Close()
		return http.StatusBadRequest, "upload SHA-256 does not match"
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return s.notWritten(ctx, err, "writing file failed")
	}
	if err := tmp.Close(); err != nil {
		return s.notWritten(ctx, err, "writing file failed")
	}
	final := s.path(sha)
	if err := os.MkdirAll(filepath.Dir(final), 0o750); err != nil {
		return s.notWritten(ctx, err, "cannot create folder")
	}
	src, _ := body.(*files.MissingBlob)
	return s.publishFile(ctx, tmp.Name(), sha, size, uploadID, src)
}

// Only the last check, rename and proof must take turns with other PUTs.
func (s *Store) publishFile(ctx context.Context, tmp, sha string, size int64, uploadID string, src *files.MissingBlob) (int, string) {
	final := s.path(sha)
	s.publish.Lock()
	defer s.publish.Unlock()
	if src != nil {
		if fi, err := os.Stat(final); err == nil && fi.Size() == size {
			src.Reused = true
			return http.StatusOK, ""
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return s.notWritten(ctx, err, "checking file failed")
		}
	}
	if err := os.Rename(tmp, final); err != nil {
		return s.notWritten(ctx, err, "storing file failed")
	}
	if uploadID == "" {
		if err := s.removeProof(sha); err != nil {
			return s.notWritten(ctx, err, "recording upload proof failed")
		}
	} else if err := s.writeProof(sha, uploadID); err != nil {
		return s.notWritten(ctx, err, "recording upload proof failed")
	}
	return http.StatusOK, ""
}

// notWritten is the answer when the server couldn't write the file for err,
// which only the log has.
func (s *Store) notWritten(ctx context.Context, err error, msg string) (int, string) {
	s.log.ErrorContext(ctx, "an uploaded file could not be stored", "step", msg, "error", err)
	if diskfull.Is(err) {
		return http.StatusInsufficientStorage, diskIsFull
	}
	return http.StatusInternalServerError, msg
}

// fileWriter keeps why the file couldn't be written, such as on a full disk:
// that isn't the client's connection.
type fileWriter struct {
	w      io.Writer
	failed error
}

func (f *fileWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if err != nil {
		f.failed = err
	}
	return n, err
}

func (s *Store) get(w http.ResponseWriter, r *http.Request, sha string) {
	_, end := tracework.Start(r.Context(), "storage.transfer")
	defer end()
	l, err := s.parse(r, sha)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	f, err := os.Open(s.path(sha))
	if errors.Is(err, fs.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.log.ErrorContext(r.Context(), "a stored file could not be read", "error", err)
		http.Error(w, "cannot open file", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		s.log.ErrorContext(r.Context(), "a stored file could not be read", "error", err)
		http.Error(w, "cannot read file", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", l.typ)
	h.Set("Content-Disposition", disposition(l.typ, l.name))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=86400, immutable")
	if media.KindOf(l.typ) == media.KindWebpage {
		// Pages are served from the server's own origin, so even if a browser
		// renders one despite the attachment disposition, it gets no script
		// execution, network or access to the server's cookies or storage.
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	}
	http.ServeContent(w, r, "", fi.ModTime(), f)
}
