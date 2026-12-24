package s3

import (
	"context"
	"errors"
	"io"
	"os"
	"syscall"

	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func (s *Store) writeStreamBlob(ctx context.Context, in *s3.PutObjectInput, size int64) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if size < 0 {
		return kernel.Invalid("s3: blob size cannot be negative")
	}
	tmp, err := os.CreateTemp("", "cadenza-s3-*")
	if err != nil {
		return temporaryBlobError(err)
	}
	defer func() {
		if cleanupErr := errors.Join(tmp.Close(), os.Remove(tmp.Name())); cleanupErr != nil {
			err = errors.Join(err, temporaryBlobError(cleanupErr))
		}
	}()
	if err := spoolBlob(ctx, tmp, in.Body, size); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return temporaryBlobError(err)
	}
	in.Body = tmp
	return s.putBlob(ctx, in)
}

func spoolBlob(ctx context.Context, dst io.Writer, src io.Reader, size int64) error {
	r := blobContextReader{ctx: ctx, src: src}
	n, err := io.Copy(dst, io.LimitReader(r, size))
	if err != nil {
		return temporaryBlobError(err)
	}
	// Read through EOF so the archive reader gets to verify its checksum,
	// without writing any more than the declared size to disk.
	extra, err := io.Copy(io.Discard, io.LimitReader(r, 1))
	if err != nil {
		return temporaryBlobError(err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if n != size || extra != 0 {
		return kernel.Invalid("s3: blob does not match its declared size of %d bytes", size)
	}
	return nil
}

type blobContextReader struct {
	ctx context.Context
	src io.Reader
}

func (r blobContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}

func temporaryBlobError(err error) error {
	var userErr *kernel.Error
	if errors.As(err, &userErr) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	e := kernel.Unavailable("s3: preparing the temporary upload file failed").
		WithFix("check that the server's temporary directory is writable and has free space")
	if errors.Is(err, syscall.ENOSPC) {
		e = kernel.Unavailable("s3: the server's temporary disk is full").
			WithFix("free space on the server's temporary disk, then try again")
	}
	e.Err = err
	return e
}
