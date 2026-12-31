package s3

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/pkg/transfer"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// ReadBlob opens a stored object's bytes, for packing a .cadenza file.
func (s *Store) ReadBlob(ctx context.Context, sha256 string) (io.ReadCloser, error) {
	if !media.ValidSHA256(sha256) {
		return nil, kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	return s.read(ctx, media.ObjectKey(sha256))
}

// ReadStaged opens the bytes put at uploadID's spare key.
func (s *Store) ReadStaged(ctx context.Context, uploadID string) (io.ReadCloser, error) {
	if !validUploadID(uploadID) {
		return nil, kernel.Invalid("s3: upload id is missing or malformed")
	}
	return s.read(ctx, stagedKey(uploadID))
}

func (s *Store) read(ctx context.Context, key string) (io.ReadCloser, error) {
	ctx, endSpan := tracework.Start(ctx, "storage.open")
	defer endSpan()
	out, err := s.api.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}, watchTransfer(transfer.Idle))
	if err != nil {
		var status interface{ HTTPStatusCode() int }
		if errors.As(err, &status) && status.HTTPStatusCode() == http.StatusNotFound {
			return nil, kernel.NotFound("%s is not stored", key)
		}
		e := kernel.Unavailable("s3: reading object failed")
		e.Err = err
		return nil, e
	}
	return out.Body, nil
}

// WriteBlob stores bytes from an opened .cadenza file under their SHA-256;
// without store checksums we check the bytes locally before sending them.
func (s *Store) WriteBlob(ctx context.Context, sha256 string, size int64, r io.Reader) error {
	ctx, endSpan := tracework.Start(ctx, "storage.write")
	defer endSpan()
	raw, err := hex.DecodeString(sha256)
	if err != nil || !media.ValidSHA256(sha256) {
		return kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	missing, _ := r.(*files.MissingBlob)
	if missing != nil {
		r = missing.Reader
	}
	in := &s3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(media.ObjectKey(sha256)), Body: r,
		ContentLength: aws.Int64(size)}
	if s.checksum == ChecksumSHA256 {
		// Direct uploads carry their proof on the object. Never replace
		// one that finished while the server was preparing its write.
		if missing != nil {
			in.IfNoneMatch = aws.String("*")
		}
		in.ChecksumSHA256 = aws.String(base64.StdEncoding.EncodeToString(raw))
	}
	// The SDK hashes HTTP request bodies before sending them and must rewind them.
	if _, seekable := r.(io.Seeker); s.checksum == ChecksumNone || s.plainHTTP && !seekable {
		err = s.writeStreamBlob(ctx, in, size, sha256)
		return s.writeResult(ctx, sha256, size, missing, true, err)
	}
	complete, err := s.putChecked(ctx, in, size)
	return s.writeResult(ctx, sha256, size, missing, complete, err)
}

// putChecked reports whether the request consumed the archive entry.
// A seekable file has already been read and hashed by the caller.
func (s *Store) putChecked(ctx context.Context, in *s3.PutObjectInput, size int64) (bool, error) {
	if _, seekable := in.Body.(io.Seeker); seekable {
		return true, s.putBlob(ctx, in, transfer.Idle)
	}
	whole := &wholeReader{r: in.Body, size: size, left: size}
	if size == 0 { // nobody reads a body that is empty
		if _, err := whole.last(); err != nil {
			return false, err
		}
	}
	damage := &damageReader{r: whole}
	in.Body = damage
	err := s.putBlob(ctx, in, transfer.Idle)
	if invalid := damage.found.Load(); err != nil && invalid != nil {
		return false, invalid
	}
	return whole.checked.Load(), err
}

func (s *Store) writeResult(ctx context.Context, sha string, size int64, src *files.MissingBlob, complete bool, err error) error {
	var status interface{ HTTPStatusCode() int }
	if src == nil || !s.VerifiesHash() || !errors.As(err, &status) || status.HTTPStatusCode() != http.StatusPreconditionFailed {
		return err
	}
	src.Reused = true
	// An early response must not stand in for validation of an archive.
	if !complete {
		return err
	}
	if got, exists, checkErr := s.Stat(ctx, sha); checkErr != nil {
		return checkErr
	} else if !exists || got != size {
		return err
	}
	return nil
}

// wholeReader passes the last of r's bytes on only once r ended right there
// without an error. A store that checks no hash keeps an object as soon as its
// declared bytes have arrived, and r says only at its end whether they are the
// right ones.
type wholeReader struct {
	r       io.Reader
	size    int64 // declared
	left    int64 // of it
	checked atomic.Bool
}

func (w *wholeReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if w.left <= 0 {
		return 0, io.EOF
	}
	if w.left == 1 {
		b, err := w.last()
		if err != nil {
			return 0, err
		}
		w.left = 0
		return copy(p, b), nil
	}
	n, err := w.r.Read(p[:min(int64(len(p)), w.left-1)])
	w.left -= int64(n)
	if errors.Is(err, io.EOF) {
		return n, errBlobSize(w.size)
	}
	return n, err
}

// last reads what is left of r, a byte at most, and the end after it.
func (w *wholeReader) last() ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(w.r, w.left+1))
	if err == nil && int64(len(b)) != w.left {
		err = errBlobSize(w.size)
	}
	if err == nil {
		w.checked.Store(true)
	}
	return b, err
}

// damageReader keeps the reader's word that the file is damaged. The store
// may answer the broken-off upload first, and its error says nothing of it.
type damageReader struct {
	r     io.Reader
	found atomic.Pointer[kernel.Error]
}

func (d *damageReader) Read(p []byte) (int, error) {
	n, err := d.r.Read(p)
	var invalid *kernel.Error
	if errors.As(err, &invalid) && invalid.Kind == kernel.KindInvalid {
		d.found.Store(invalid)
	}
	return n, err
}

func (s *Store) putBlob(ctx context.Context, in *s3.PutObjectInput, idle time.Duration) error {
	if _, err := s.api.PutObject(ctx, in, watchTransfer(idle)); err != nil {
		var invalid *kernel.Error
		if errors.As(err, &invalid) && invalid.Kind == kernel.KindInvalid {
			return invalid
		}
		e := kernel.Unavailable("s3: storing object failed")
		e.Err = err
		return e
	}
	return nil
}

func watchTransfer(idle time.Duration) func(*s3.Options) {
	return func(o *s3.Options) { o.HTTPClient = transfer.Client{Base: o.HTTPClient, Idle: idle} }
}
