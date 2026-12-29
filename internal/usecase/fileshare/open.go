package fileshare

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/artifactlang"
	"github.com/mutex-solutions/cadenza/internal/pkg/jsonlist"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// maxSource bounds the address of the server a copy was saved from.
const maxSource = 300

// maxArtifactID bounds the id a file gives its artifact, far above a server's own.
const maxArtifactID = 300

// maxViewParts is how many parts a filled template's view can have: as many as
// all pages together hold.
const maxViewParts = template.MaxPages * template.MaxSlots

// Open opens a .cadenza file the owner uploaded. The signature is
// checked before anything else; a file from someone not accepted before
// only shows who sent what, until the owner accepts them. When asked to
// check, a file of an artifact the owner still has names that one instead.
// Opened, it is a new read-only artifact marked with where it came from.
func (s *Service) Open(ctx context.Context, owner kernel.OwnerID, in OpenFileInput) (OpenFileOutput, error) {
	if err := in.File.Validate(); err != nil {
		return OpenFileOutput{}, err
	}
	source, err := sourceAddress(in.Source)
	if err != nil {
		return OpenFileOutput{}, err
	}
	if err := s.d.Files.Confirm(ctx, owner, []media.FileRef{in.File}); err != nil {
		return OpenFileOutput{}, err
	}
	release, err := s.opening.takeInTime(ctx, owner)
	if err != nil {
		return OpenFileOutput{}, err
	}
	defer release()
	stored, done, err := s.fetch(ctx, in.File)
	if err != nil {
		return OpenFileOutput{}, err
	}
	defer done()
	f, err := cadenzafile.Open(stored, in.File.Size, s.d.Limits)
	if err != nil {
		return OpenFileOutput{}, err
	}
	// Shown beside the sender before the owner accepts them, and kept with the artifact.
	f.Manifest.Artifact.Title = kernel.CleanTitle(f.Manifest.Artifact.Title)
	m := f.Manifest
	// Refused before the owner is asked about the sender and before any of the file's bytes are stored.
	sender, err := checkManifest(m)
	if err != nil {
		return OpenFileOutput{}, err
	}
	known, err := s.known(ctx, owner, m.Sender.Key)
	if err != nil {
		return OpenFileOutput{}, err
	}
	out := OpenFileOutput{Status: OpenFileNeedsOK, Title: m.Artifact.Title, Version: m.Artifact.Version,
		Files: len(f.Files()), Sender: FileSender{Name: sender, Fingerprint: m.Sender.Fingerprint(), New: !known}}
	if !known && !in.Accept {
		return out, nil
	}
	if in.Check {
		if out.Have, err = s.have(ctx, owner, m); err != nil {
			return OpenFileOutput{}, err
		}
		if out.Have != nil {
			out.Status = OpenFileHaveIt
			return out, nil
		}
	}
	if out.ArtifactID, err = s.add(ctx, owner, f, source, !known); err != nil {
		return OpenFileOutput{}, err
	}
	out.Status = OpenFileOpened
	return out, nil
}

// checkManifest refuses files named like a secrets file, more attachments than
// an artifact holds, an artifact id no server gives, a title longer than an
// artifact's and a sender name with control characters, and returns the name as it may be shown. Text
// direction marks are taken out, not refused: earlier versions wrote them, and
// Arabic and Hebrew keyboards type them.
func checkManifest(m cadenzafile.Manifest) (string, error) {
	name := kernel.CleanName(kernel.ShortName(m.Sender.Name))
	if strings.IndexFunc(m.Sender.Name, unicode.IsControl) >= 0 || checkName(name) != nil {
		return "", kernel.Invalid("not a valid Cadenza file: its sender name is not allowed")
	}
	if len(m.Artifact.ID) > maxArtifactID {
		return "", kernel.Invalid("not a valid Cadenza file: its artifact id is too long")
	}
	if utf8.RuneCountInString(textform.Compose(kernel.ShortName(m.Artifact.Title))) > library.MaxTitle {
		return "", kernel.Invalid("not a valid Cadenza file: its title is too long")
	}
	if err := artifactlang.Check(m.Artifact.Lang); err != nil {
		return "", err
	}
	for _, ref := range slices.Concat(m.Artifact.Files, m.Artifact.BlockFiles) {
		if err := media.RefuseSecretFile(ref.Name); err != nil {
			return "", err
		}
	}
	return name, library.CheckPortableFiles(m.Artifact.Kind, m.Artifact.Files, len(m.Artifact.Blocks))
}

// fetch opens the stored file for reading at any place, which ZIP reading
// needs: where storage has it as a file of its own that one, else a temporary
// copy. Call done once it is read.
func (s *Service) fetch(ctx context.Context, ref media.FileRef) (stored io.ReaderAt, done func(), err error) {
	rc, err := s.d.Blobs.ReadBlob(ctx, ref.SHA256)
	if err != nil {
		return nil, nil, err
	}
	if f, ok := rc.(*os.File); ok {
		if info, err := f.Stat(); err == nil && info.Size() == ref.Size {
			return f, func() { f.Close() }, nil
		}
	}
	defer rc.Close()
	tmp, err := s.tempFile("open-*" + cadenzafile.Ext)
	if err != nil {
		return nil, nil, err
	}
	done = func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}
	n, err := io.Copy(tmp, io.LimitReader(rc, ref.Size+1))
	if err == nil && n != ref.Size {
		err = kernel.Invalid("the stored file is not %d bytes", ref.Size)
	}
	if err != nil {
		done()
		return nil, nil, err
	}
	return tmp, done, nil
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

// sourceAddress checks the address of the server a copy was saved from: a
// web address, kept without a path. Empty stays empty.
func sourceAddress(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > maxSource || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", kernel.Invalid("the source is not a server address").WithFix("use the address of the server the copy comes from, like https://cadenza.example.com")
	}
	return u.Scheme + "://" + u.Host, nil
}

// add stores the artifact with its files and where it came from, and with
// accept that the owner accepted its sender: all or nothing.
func (s *Service) add(ctx context.Context, owner kernel.OwnerID, f *cadenzafile.File, source string, accept bool) (string, error) {
	// All of it before any of its files is stored, which would use up storage.
	if err := s.d.Library.RoomForArtifact(ctx, owner); err != nil {
		return "", err
	}
	m := f.Manifest
	blocks, err := importedBlocks(f)
	if err != nil {
		return "", err
	}
	in := library.Imported{Kind: m.Artifact.Kind, Lang: m.Artifact.Lang, Title: m.Artifact.Title,
		Body: f.Body, Files: m.Artifact.Files, Blocks: blocks}
	shown, text, err := s.d.Library.CheckImport(ctx, &in, reader(f))
	if err != nil {
		return "", err
	}
	owned, err := s.fromFile(ctx, owner, f, shown)
	if err != nil {
		return "", err
	}
	if in.Remember, err = s.remember(owner, m, source, accept); err != nil {
		return "", err
	}
	var out library.PublishOutput
	err = s.store(ctx, owner, f, owned, text, func(record files.RecordFiles) error {
		in.Record = record
		out, err = s.d.Library.Import(ctx, owner, in)
		return err
	})
	return out.ArtifactID, err
}

// remember stores what is remembered of an opened file: where the artifact
// came from, that it was opened and, with accept, that its sender is accepted.
func (s *Service) remember(owner kernel.OwnerID, m cadenzafile.Manifest, source string, accept bool) (func(context.Context, library.ImportSettings, string) error, error) {
	sender := kernel.CleanName(kernel.ShortName(m.Sender.Name))
	from := library.FileOrigin{Sender: sender, Fingerprint: m.Sender.Fingerprint(), Title: m.Artifact.Title,
		Version: m.Artifact.Version, OpenedAt: kernel.Millis(s.d.Clock.Now())}
	if source != "" {
		from.Source, from.ArtifactID = source, m.Artifact.ID
	}
	origin, err := json.Marshal(from)
	if err != nil {
		return nil, kernel.Internal(err, "encode origin")
	}
	return func(ctx context.Context, st library.ImportSettings, id string) error {
		if err := st.SetSetting(ctx, originKey(owner, id), string(origin)); err != nil {
			return err
		}
		if m.Artifact.ID != "" {
			before, err := opened(ctx, st, owner, m)
			if err != nil {
				return err
			}
			list, err := withOpened(before, id)
			if err != nil {
				return err
			}
			if err := st.SetSetting(ctx, openedKey(owner, m), list); err != nil {
				return err
			}
		}
		if !accept {
			return nil
		}
		return st.SetSetting(ctx, acceptedKey(owner, m.Sender.Key), sender)
	}, nil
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
		if jsonlist.Check(bf.Data) != nil || jsonlist.Check(bf.View) != nil {
			return nil, kernel.Invalid("not a valid Cadenza file: a filled template %s", library.TooManyLists)
		}
		if err := checkViewParts(bf.View); err != nil {
			return nil, err
		}
		bf.Data, bf.View = library.StoredBlockNames(bf.Data, bf.View)
		out = append(out, library.ImportedBlock{Index: b.Index, Data: bf.Data, View: bf.View})
	}
	return out, nil
}

// checkViewParts counts a view's parts and pages before it is decoded, so it
// never takes more memory than its text.
func checkViewParts(view json.RawMessage) error {
	parts := jsonlist.Bounded{Max: maxViewParts}
	v := struct {
		Slots jsonlist.Bounded `json:"slots"`
		Pages jsonlist.Bounded `json:"pages"`
	}{parts, parts}
	if err := json.Unmarshal(view, &v); errors.Is(err, jsonlist.ErrTooLong) {
		return kernel.Invalid("not a valid Cadenza file: a filled template has more than %d parts", maxViewParts)
	} else if err != nil {
		return kernel.Invalid("not a valid Cadenza file: a filled template is unreadable")
	}
	return nil
}
