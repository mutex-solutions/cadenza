package fileshare

import (
	"context"
	"encoding/json"
	"io"
	"os"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Open opens a .cadenza file the owner uploaded. The signature is
// checked before anything else; a file from someone not accepted before
// only shows who sent what, until the owner accepts them. Opened, it is a
// new read-only artifact marked with where it came from.
func (s *Service) Open(ctx context.Context, owner kernel.OwnerID, in OpenFileInput) (OpenFileOutput, error) {
	if err := in.File.Validate(); err != nil {
		return OpenFileOutput{}, err
	}
	if err := s.d.Files.Confirm(ctx, owner, []media.FileRef{in.File}); err != nil {
		return OpenFileOutput{}, err
	}
	tmp, err := s.fetch(ctx, in.File)
	if err != nil {
		return OpenFileOutput{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	f, err := cadenzafile.Open(tmp, in.File.Size, s.d.Limits)
	if err != nil {
		return OpenFileOutput{}, err
	}
	m := f.Manifest
	if err := checkName(m.Sender.Name); err != nil {
		return OpenFileOutput{}, kernel.Invalid("not a valid Cadenza file: its sender name is not allowed")
	}
	// Refused before the owner is asked about the sender and before any of the file's bytes are stored.
	for _, ref := range m.Artifact.Files {
		if err := media.RefuseSecretFile(ref.Name); err != nil {
			return OpenFileOutput{}, err
		}
	}
	known, err := s.known(ctx, owner, m.Sender.Key)
	if err != nil {
		return OpenFileOutput{}, err
	}
	out := OpenFileOutput{Status: OpenFileNeedsOK, Title: m.Artifact.Title, Version: m.Artifact.Version,
		Files: len(f.Files()), Sender: FileSender{Name: m.Sender.Name, Fingerprint: m.Sender.Fingerprint(), New: !known}}
	if !known && !in.Accept {
		return out, nil
	}
	if out.ArtifactID, err = s.add(ctx, owner, f); err != nil {
		return OpenFileOutput{}, err
	}
	if !known {
		if err := s.d.Settings.SetSetting(ctx, acceptedKey(owner, m.Sender.Key), m.Sender.Name); err != nil {
			return OpenFileOutput{}, err
		}
	}
	out.Status = OpenFileOpened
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
	if key == s.ownKey(owner) {
		return true, nil
	}
	_, err := s.d.Settings.GetSetting(ctx, acceptedKey(owner, key))
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) add(ctx context.Context, owner kernel.OwnerID, f *cadenzafile.File) (string, error) {
	if err := s.charge(ctx, owner, f); err != nil {
		return "", err
	}
	m := f.Manifest
	for _, sha := range f.Hashes() {
		if err := s.storeFile(ctx, f, sha); err != nil {
			return "", err
		}
	}
	if err := s.d.Files.Adopt(ctx, owner, ownedFiles(f)); err != nil {
		return "", err
	}
	blocks, err := importedBlocks(f)
	if err != nil {
		return "", err
	}
	out, err := s.d.Library.Import(ctx, owner, library.Imported{Title: m.Artifact.Title, Body: f.Body, Files: m.Artifact.Files, Blocks: blocks})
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

// importedBlocks reads the file's filled templates.
func importedBlocks(f *cadenzafile.File) ([]library.ImportedBlock, error) {
	var out []library.ImportedBlock
	for _, b := range f.Manifest.Artifact.Blocks {
		raw, err := f.View(b)
		if err != nil {
			return nil, err
		}
		var bf blockFile
		if err := json.Unmarshal(raw, &bf); err != nil {
			return nil, kernel.Invalid("not a valid Cadenza file: a filled template is unreadable")
		}
		out = append(out, library.ImportedBlock{Index: b.Index, Data: bf.Data, View: bf.View})
	}
	return out, nil
}

// charge refuses a file whose contents would take the owner over their
// storage limit, before any of it is written.
func (s *Service) charge(ctx context.Context, owner kernel.OwnerID, f *cadenzafile.File) error {
	if s.d.Quota == nil {
		return nil
	}
	var total int64
	for _, sha := range f.Hashes() {
		total += f.Size(sha)
	}
	return s.d.Quota.AllowBytes(ctx, owner, total)
}

// ownedFiles are the refs of every file inside f, named where the manifest
// names them: the owner holds all of their bytes in the .cadenza file.
func ownedFiles(f *cadenzafile.File) []media.FileRef {
	refs := f.Files()
	for _, sha := range f.Hashes() {
		refs = append(refs, media.FileRef{SHA256: sha, Size: f.Size(sha)})
	}
	return refs
}

// storeFile stores one of the file's files. Bytes already stored are still
// read from the .cadenza file and checked against their hash: opening a
// file whose manifest only names a hash must not hand the owner someone
// else's bytes.
func (s *Service) storeFile(ctx context.Context, f *cadenzafile.File, sha string) error {
	_, ok, err := s.d.Blobs.Stat(ctx, sha)
	if err != nil {
		return err
	}
	rc, err := f.OpenFile(sha)
	if err != nil {
		return err
	}
	defer rc.Close()
	if ok {
		if _, err := io.Copy(io.Discard, rc); err != nil {
			return kernel.Invalid("not a valid Cadenza file: file %s does not match its hash", sha[:12])
		}
		return nil
	}
	return s.d.Blobs.WriteBlob(ctx, sha, f.Size(sha), rc)
}
