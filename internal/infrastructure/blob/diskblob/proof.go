package diskblob

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// proofPath is where the id of the upload that wrote sha lives. Proofs sit
// outside the sha256 tree so backups copy only file bytes and a restore
// starts without upload proofs, which is safe: old grants simply stop
// confirming.
func (s *Store) proofPath(sha256 string) string {
	return filepath.Join(s.dir, "proofs", sha256[:2], sha256[2:])
}

// writeProof records uploadID as sha's proof with an atomic rename, after the
// bytes themselves are in place.
func (s *Store) writeProof(sha256, uploadID string) error {
	dst := s.proofPath(sha256)
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Join(s.dir, "tmp"), "proof-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.WriteString(uploadID); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

// removeProof drops any proof for sha, for bytes the server wrote itself.
func (s *Store) removeProof(sha256 string) error {
	err := os.Remove(s.proofPath(sha256))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// UploadProof returns the stored file's size and the id of the upload that
// wrote it, or "" when the server wrote the bytes itself.
func (s *Store) UploadProof(ctx context.Context, sha256 string) (int64, string, bool, error) {
	size, exists, err := s.Stat(ctx, sha256)
	if err != nil || !exists {
		return size, "", exists, err
	}
	b, err := os.ReadFile(s.proofPath(sha256))
	if errors.Is(err, fs.ErrNotExist) {
		return size, "", true, nil
	}
	if err != nil {
		e := kernel.Unavailable("diskblob: reading upload proof failed")
		e.Err = err
		return 0, "", false, e
	}
	return size, strings.TrimSpace(string(b)), true, nil
}
