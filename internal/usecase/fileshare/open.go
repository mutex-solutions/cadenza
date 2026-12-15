package fileshare

import (
	"context"
	"encoding/json"
	"io"
	"os"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Open opens a .cadenza file the owner uploaded (R78). The signature is
// checked before anything else; a file from someone not accepted before
// only shows who sent what, until the owner accepts them. Opened, it is a
// new read-only artifact marked with where it came from.
func (s *Service) Open(ctx context.Context, owner kernel.OwnerID, in spec.OpenFileInput) (spec.OpenFileOutput, error) {
	if err := in.File.Validate(); err != nil {
		return spec.OpenFileOutput{}, err
	}
	if err := s.d.Files.Confirm(ctx, owner, []media.FileRef{in.File}); err != nil {
		return spec.OpenFileOutput{}, err
	}
	tmp, err := s.fetch(ctx, in.File)
	if err != nil {
		return spec.OpenFileOutput{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	f, err := cadenzafile.Open(tmp, in.File.Size, s.d.Limits)
	if err != nil {
		return spec.OpenFileOutput{}, err
	}
	m := f.Manifest
	if err := checkName(m.Sender.Name); err != nil {
		return spec.OpenFileOutput{}, kernel.Invalid("not a valid Cadenza file: its sender name is not allowed")
	}
	known, err := s.known(ctx, owner, m.Sender.Key)
	if err != nil {
		return spec.OpenFileOutput{}, err
	}
	out := spec.OpenFileOutput{Status: spec.OpenFileNeedsOK, Title: m.Artifact.Title, Version: m.Artifact.Version,
		Files: len(m.Artifact.Files), Sender: spec.FileSender{Name: m.Sender.Name, Fingerprint: m.Sender.Fingerprint(), New: !known}}
	if !known && !in.Accept {
		return out, nil
	}
	if out.ArtifactID, err = s.add(ctx, owner, f); err != nil {
		return spec.OpenFileOutput{}, err
	}
	if !known {
		if err := s.d.Settings.SetSetting(ctx, acceptedKey(owner, m.Sender.Key), m.Sender.Name); err != nil {
			return spec.OpenFileOutput{}, err
		}
	}
	out.Status = spec.OpenFileOpened
	return out, nil
}

// fetch copies the stored file to a temporary file, which ZIP reading needs.
func (s *Service) fetch(ctx context.Context, ref media.FileRef) (*os.File, error) {
	rc, err := s.d.Blobs.ReadBlob(ctx, ref.SHA256)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	tmp, err := s.tempFile("open-*" + cadenzafile.Ext)
	if err != nil {
		return nil, err
	}
	n, err := io.Copy(tmp, io.LimitReader(rc, ref.Size+1))
	if err == nil && n != ref.Size {
		err = kernel.Invalid("the stored file is not %d bytes", ref.Size)
	}
	if err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, err
	}
	return tmp, nil
}

// known reports whether the owner exported files with this key or accepted
// its sender before.
func (s *Service) known(ctx context.Context, owner kernel.OwnerID, key string) (bool, error) {
	if key == s.ownKey() {
		return true, nil
	}
	_, err := s.d.Settings.GetSetting(ctx, acceptedKey(owner, key))
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil, err
}

// add stores the file's files the server does not have yet, adds the
// artifact and records its origin.
func (s *Service) add(ctx context.Context, owner kernel.OwnerID, f *cadenzafile.File) (string, error) {
	for _, sha := range f.Hashes() {
		if err := s.storeFile(ctx, f, sha); err != nil {
			return "", err
		}
	}
	m := f.Manifest
	out, err := s.d.Library.Import(ctx, owner, library.Imported{Title: m.Artifact.Title, Body: f.Body, Files: m.Artifact.Files})
	if err != nil {
		return "", err
	}
	origin, err := json.Marshal(library.FileOrigin{Sender: m.Sender.Name, Fingerprint: m.Sender.Fingerprint(), Title: m.Artifact.Title,
		Version: m.Artifact.Version, OpenedAt: kernel.Millis(s.d.Clock.Now())})
	if err != nil {
		return "", kernel.Internal(err, "encode origin")
	}
	return out.ArtifactID, s.d.Settings.SetSetting(ctx, originKey(owner, out.ArtifactID), string(origin))
}

func (s *Service) storeFile(ctx context.Context, f *cadenzafile.File, sha string) error {
	if _, ok, err := s.d.Blobs.Stat(ctx, sha); err != nil || ok {
		return err
	}
	rc, err := f.OpenFile(sha)
	if err != nil {
		return err
	}
	defer rc.Close()
	return s.d.Blobs.WriteBlob(ctx, sha, f.Size(sha), rc)
}
