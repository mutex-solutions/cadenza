package diskblob

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Check writes and removes a small file in the folder's tmp directory, for
// the server's health check: a full or read-only disk fails it. Any failure
// is kernel.KindUnavailable.
func (s *Store) Check(context.Context) error {
	f, err := os.CreateTemp(filepath.Join(s.dir, "tmp"), "health-*")
	if err == nil {
		_, werr := f.Write([]byte("ok"))
		err = errors.Join(werr, f.Close(), os.Remove(f.Name()))
	}
	if err != nil {
		e := kernel.Unavailable("diskblob: the folder is not writable")
		e.Err = err
		return e
	}
	return nil
}
