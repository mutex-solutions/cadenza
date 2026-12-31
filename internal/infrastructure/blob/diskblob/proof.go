package diskblob

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// proofPath is where the id of the latest upload that wrote sha lives. Proofs sit
// outside the sha256 tree so backups copy only file bytes and a restore
// starts without upload proofs, which is safe: old grants simply stop
// confirming.
func (s *Store) proofPath(sha256 string) string {
	return filepath.Join(s.dir, "proofs", sha256[:2], sha256[2:])
}

// earlierPath is where the ids of the uploads before the latest live, while they
// may still be confirmed: a line each, with the time it came in unix ms. They
// have a file of their own because older servers read all of proofPath as one id.
func (s *Store) earlierPath(sha256 string) string { return s.proofPath(sha256) + ".earlier" }

// writeProof records uploadID as sha's latest proof, after the bytes themselves
// are in place. The one it replaces is among the earlier ones first, so it is
// known at every moment. The caller holds s.publish.
func (s *Store) writeProof(sha256, uploadID string) error {
	earlier, err := s.earlierProofs(sha256, uploadID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.proofPath(sha256)), 0o750); err != nil {
		return err
	}
	if earlier == "" {
		err = removeIfThere(s.earlierPath(sha256))
	} else {
		err = s.replace(s.earlierPath(sha256), earlier)
	}
	if err != nil {
		return err
	}
	return s.replace(s.proofPath(sha256), uploadID)
}

// replace writes the file at dst with an atomic rename.
func (s *Store) replace(dst, content string) error {
	tmp, err := os.CreateTemp(filepath.Join(s.dir, "tmp"), "proof-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.WriteString(content); err != nil {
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
	return os.Rename(tmp.Name(), dst) //nolint:gosec // the name is a checked SHA-256 (Handler)
}

// earlierProofs are the lines for the uploads known so far, without uploadID and
// those too old to be confirmed.
func (s *Store) earlierProofs(sha256, uploadID string) (string, error) {
	oldest := s.clock.Now().Add(-files.UploadGrantTTL).UnixMilli()
	var out strings.Builder
	keep := func(id string, came int64) {
		if id != "" && id != uploadID && came >= oldest {
			fmt.Fprintf(&out, "%s %d\n", id, came)
		}
	}
	latest, err := readIfThere(s.proofPath(sha256))
	if err != nil {
		return "", err
	}
	if latest = strings.TrimSpace(latest); latest != "" {
		fi, err := os.Stat(s.proofPath(sha256))
		if err != nil {
			return "", err
		}
		keep(latest, fi.ModTime().UnixMilli())
	}
	earlier, err := readIfThere(s.earlierPath(sha256))
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(earlier) {
		id, at, _ := strings.Cut(strings.TrimSpace(line), " ")
		if came, err := strconv.ParseInt(at, 10, 64); err == nil && id != latest {
			keep(id, came)
		}
	}
	return out.String(), nil
}

// HasUpload reports whether uploadID is one of the uploads that brought sha's
// bytes and may still be confirmed.
func (s *Store) HasUpload(_ context.Context, sha256, uploadID string) (bool, error) {
	if !media.ValidSHA256(sha256) || uploadID == "" {
		return false, nil
	}
	// In this order: writeProof moves an id from the first file to the second.
	for _, path := range []string{s.proofPath(sha256), s.earlierPath(sha256)} {
		ids, err := readIfThere(path)
		if err != nil {
			e := kernel.Unavailable("diskblob: reading upload proof failed")
			e.Err = err
			return false, e
		}
		for line := range strings.Lines(ids) {
			if id, _, _ := strings.Cut(strings.TrimSpace(line), " "); id == uploadID {
				return true, nil
			}
		}
	}
	return false, nil
}

// removeProof drops any proof for sha, for bytes the server wrote itself.
func (s *Store) removeProof(sha256 string) error {
	if err := removeIfThere(s.earlierPath(sha256)); err != nil {
		return err
	}
	return removeIfThere(s.proofPath(sha256))
}

func readIfThere(path string) (string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) { //nolint:gosec // as in replace
		return err
	}
	return nil
}

// UploadProof returns the stored file's size and the id of the latest upload that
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
