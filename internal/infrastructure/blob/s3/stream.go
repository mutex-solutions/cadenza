package s3

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"runtime"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/transfer"
)

// Match the two simultaneous account imports without letting file opens add unbounded staging.
const maxConcurrentBlobSpools = 2

var blobSpoolSlots = make(chan struct{}, maxConcurrentBlobSpools)

// Match disk uploads' size-based budget so a stalled store can't monopolize a staging slot.
func stagedUploadTimeout(size int64) time.Duration {
	const grace, limit = 30 * time.Second, 10 * time.Minute
	bytes := min(size, int64(limit/time.Second)*media.MB)
	seconds := (bytes + media.MB - 1) / media.MB
	return min(limit, grace+time.Duration(seconds)*time.Second)
}

func (s *Store) writeStreamBlob(ctx context.Context, in *s3.PutObjectInput, size int64, sha string) (err error) {
	select {
	case blobSpoolSlots <- struct{}{}:
		defer func() { <-blobSpoolSlots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	idle := s.spoolTimeout(size)
	staging, watch := transfer.Watch(ctx, idle)
	defer watch.Stop()
	defer func() {
		stalled := errors.Is(err, context.Canceled) && errors.Is(context.Cause(staging), context.DeadlineExceeded)
		if ctx.Err() == nil && (stalled || errors.Is(err, context.DeadlineExceeded)) {
			e := kernel.Unavailable("s3: storing object timed out").WithFix("check that the object store is responding, then try again")
			e.Err = context.DeadlineExceeded
			err = e
		}
	}()
	tmp, err := os.CreateTemp("", "cadenza-s3-*")
	if err != nil {
		return temporaryBlobError(err)
	}
	// Windows is cross-built in CI; its open temporary files cannot be unlinked.
	if runtime.GOOS == "windows" {
		defer os.Remove(tmp.Name())
	}
	defer tmp.Close()
	if runtime.GOOS != "windows" {
		if err := os.Remove(tmp.Name()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return temporaryBlobError(err)
		}
	}
	if err := s.spoolUpload(staging, tmp, watch.Reader(in.Body), size, sha); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return temporaryBlobError(err)
	}
	watch.Stop()
	in.Body = tmp
	return s.putBlob(ctx, in, idle)
}

func (s *Store) spoolUpload(ctx context.Context, dst io.Writer, src io.Reader, size int64, sha string) error {
	if s.checksum != ChecksumNone {
		return spoolBlob(ctx, dst, src, size)
	}
	h := sha256.New()
	if err := spoolBlob(ctx, io.MultiWriter(dst, h), src, size); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != sha {
		return kernel.Invalid("s3: blob does not match its declared hash")
	}
	return nil
}

func spoolBlob(ctx context.Context, dst io.Writer, src io.Reader, size int64) error {
	r := blobContextReader{ctx: ctx, src: src}
	n, err := io.Copy(blobSpoolWriter{dst}, io.LimitReader(r, size))
	if err != nil {
		return err
	}
	// Read through EOF so the archive reader gets to verify its checksum,
	// without writing any more than the declared size to disk.
	extra, err := io.Copy(io.Discard, io.LimitReader(r, 1))
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if n != size || extra != 0 {
		return errBlobSize(size)
	}
	return nil
}

func errBlobSize(size int64) error {
	return kernel.Invalid("s3: blob does not match its declared size of %d bytes", size).
		WithFix("create a fresh export and try again")
}

type blobContextReader struct {
	ctx context.Context
	src io.Reader
}

func (r blobContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.src.Read(p)
	var userErr *kernel.Error
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &userErr) {
		return n, err
	}
	e := kernel.Invalid("the attachment is damaged or cannot be read").WithFix("create a fresh export and try again")
	e.Err = err
	return n, e
}

type blobSpoolWriter struct{ dst io.Writer }

func (w blobSpoolWriter) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	if err != nil {
		return n, temporaryBlobError(err)
	}
	return n, nil
}

func temporaryBlobError(err error) error {
	e := kernel.Unavailable("s3: preparing the temporary upload file failed").
		WithFix("check that the server's temporary directory (TMPDIR) is writable and has free space")
	if errors.Is(err, syscall.ENOSPC) {
		e = kernel.Unavailable("s3: the server's temporary disk is full").
			WithFix("free space in the server's temporary directory, or set TMPDIR to a larger one, then try again")
	}
	e.Err = err
	return e
}
