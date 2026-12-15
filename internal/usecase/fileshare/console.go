package fileshare

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// ExportTo exports an artifact and writes the file to w, for the server
// console (cadenza-server export).
func (s *Service) ExportTo(ctx context.Context, owner kernel.OwnerID, id string, in ExportFileInput, w io.Writer) (ExportFileOutput, error) {
	out, err := s.Export(ctx, owner, id, in)
	if err != nil {
		return out, err
	}
	rc, err := s.d.Blobs.ReadBlob(ctx, out.File.SHA256)
	if err != nil {
		return out, err
	}
	defer rc.Close()
	_, err = io.Copy(w, rc)
	return out, err
}

// OpenPath stores a .cadenza file from this computer as one of the owner's
// files, then opens it like Open, for the server console (cadenza-server open).
func (s *Service) OpenPath(ctx context.Context, owner kernel.OwnerID, path string, accept bool) (OpenFileOutput, error) {
	f, err := os.Open(path)
	if err != nil {
		return OpenFileOutput{}, err
	}
	defer f.Close()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return OpenFileOutput{}, err
	}
	ref := media.FileRef{SHA256: hex.EncodeToString(h.Sum(nil)), Size: size, Type: media.TypeOctetStream, Name: filepath.Base(path)}
	if err := ref.Validate(); err != nil {
		return OpenFileOutput{}, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return OpenFileOutput{}, err
	}
	if err := s.d.Blobs.WriteBlob(ctx, ref.SHA256, size, f); err != nil {
		return OpenFileOutput{}, err
	}
	if err := s.d.Files.Adopt(ctx, owner, []media.FileRef{ref}); err != nil {
		return OpenFileOutput{}, err
	}
	return s.Open(ctx, owner, OpenFileInput{File: ref, Accept: accept})
}
