package fileshare

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/titleslug"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Export saves one version of an artifact, the latest unless another is
// named, as a signed .cadenza file with every file it shows, stores it as
// one of the owner's files and returns a link to it.
func (s *Service) Export(ctx context.Context, owner kernel.OwnerID, id string, in ExportFileInput) (ExportFileOutput, error) {
	name, err := s.senderName(ctx, owner, in.SenderName)
	if err != nil {
		return ExportFileOutput{}, err
	}
	ex, err := s.d.Library.Export(ctx, owner, id, in.Version)
	if err != nil {
		return ExportFileOutput{}, err
	}
	m := cadenzafile.Manifest{CreatedAt: kernel.Millis(s.d.Clock.Now()), Sender: cadenzafile.Sender{Name: name},
		Artifact: cadenzafile.Artifact{Lang: ex.Lang, ID: ex.ID, Title: ex.Title, Kind: ex.Kind, Version: ex.Version, Files: ex.Files}}
	stored := func(ctx context.Context, sha string) (io.ReadCloser, error) { return s.d.Files.Open(ctx, owner, sha) }
	ref, err := s.pack(ctx, owner, s.accountKey(owner), m, ex, stored)
	if err != nil {
		return ExportFileOutput{}, err
	}
	link, err := s.d.Files.AdoptedURL(ctx, ref)
	if err != nil {
		return ExportFileOutput{}, err
	}
	return ExportFileOutput{File: ref, URL: link.URL, SenderName: name, Version: ex.Version, Note: ExportFileNote}, nil
}

// storeOne records a packed or local file. A refusal takes away only
// bytes this call wrote. Release the pin before asking for cleanup.
func (s *Service) storeOne(ctx context.Context, owner kernel.OwnerID, ref media.FileRef, r io.Reader) error {
	hashes := []string{ref.SHA256}
	created := false
	err := func() error {
		defer s.d.Files.LockFiles(hashes)()
		stored, err := s.stored(ctx, ref.SHA256, ref.Size)
		if err != nil {
			return err
		}
		if !stored {
			src := &files.MissingBlob{Reader: r}
			err = s.d.Blobs.WriteBlob(ctx, ref.SHA256, ref.Size, src)
			created = !src.Reused && !kernel.Is(err, kernel.KindInvalid)
			if err != nil {
				return err
			}
		}
		return s.d.Files.Adopt(ctx, owner, []media.FileRef{ref})
	}()
	if err != nil && created {
		return errors.Join(err, s.dropFiles(ctx, hashes))
	}
	return err
}

// pack writes the file to a temporary file while hashing it, checks its size
// against the limit of the files nothing uses, then stores it. What is too large is
// refused before a file is read, or as soon as the packed bytes show it.
func (s *Service) pack(ctx context.Context, owner kernel.OwnerID, key ed25519.PrivateKey, m cadenzafile.Manifest, ex library.Exported,
	src cadenzafile.Source) (media.FileRef, error) {
	b, err := prepareExport(&m, ex.Blocks, nil)
	if err != nil {
		return media.FileRef{}, err
	}
	limit := media.MaxBytes(media.TypeOctetStream)
	if size := packedAlready(m.Artifact); size-size/10 > limit {
		return media.FileRef{}, tooLarge("the file would be %s; the limit is %s", media.HumanSize(size), media.HumanSize(limit))
	}
	release, err := s.packing.takeInTime(ctx, owner)
	if err != nil {
		return media.FileRef{}, err
	}
	defer release()
	tmp, err := s.tempFile("export-*" + cadenzafile.Ext)
	if err != nil {
		return media.FileRef{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	write := func(m cadenzafile.Manifest, b blocks) error {
		w := &limitedWriter{w: io.MultiWriter(tmp, h), left: limit}
		return cadenzafile.Write(ctx, w, m, cadenzafile.Content{Body: ex.Body, Text: b.text}, key, b.source(src))
	}
	if err = write(m, b); errors.Is(err, errOverLimit) {
		err = s.fewerPreviews(ctx, m.Artifact, func(drop map[string]bool) error {
			if err := tmp.Truncate(0); err != nil {
				return err
			}
			if _, err := tmp.Seek(0, io.SeekStart); err != nil {
				return err
			}
			h.Reset()
			retry := m
			trimmed, err := prepareExport(&retry, ex.Blocks, drop)
			if err != nil {
				return err
			}
			return write(retry, trimmed)
		})
	}
	if errors.Is(err, errOverLimit) {
		return media.FileRef{}, tooLarge("the file would be over %s, which is the limit", media.HumanSize(limit))
	}
	if err != nil {
		return media.FileRef{}, err
	}
	return s.storeExport(ctx, owner, tmp, hex.EncodeToString(h.Sum(nil)), titleslug.Of(ex.Title)+cadenzafile.Ext)
}

func (s *Service) storeExport(ctx context.Context, owner kernel.OwnerID, tmp *os.File, hash, name string) (media.FileRef, error) {
	size, err := tmp.Seek(0, io.SeekCurrent)
	if err != nil {
		return media.FileRef{}, err
	}
	ref := media.FileRef{Name: name, SHA256: hash, Size: size, Type: media.TypeOctetStream}
	if s.d.Quota != nil {
		if err := s.d.Quota.AllowKept(ctx, owner, size); err != nil {
			return media.FileRef{}, err
		}
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return media.FileRef{}, err
	}
	return ref, s.storeOne(ctx, owner, ref, tmp)
}

func tooLarge(format string, args ...any) error {
	return kernel.Invalid(format, args...).WithFix("export an artifact with smaller files")
}

// packedAlready is the size of the pictures and videos an artifact brings.
// Packing makes them hardly smaller; how small other files get shows only then.
func packedAlready(a cadenzafile.Artifact) int64 {
	var size int64
	seen := map[string]bool{}
	for _, f := range slices.Concat(a.Files, a.BlockFiles) {
		if kind := media.KindOf(f.Type); (kind == media.KindImage || kind == media.KindVideo) && !seen[f.SHA256] {
			seen[f.SHA256] = true
			size += f.Size
		}
	}
	return size
}

var errOverLimit = errors.New("over the size limit")

// limitedWriter fails the write that goes over left bytes.
type limitedWriter struct {
	w    io.Writer
	left int64
}

func (l *limitedWriter) Write(b []byte) (int, error) {
	if l.left -= int64(len(b)); l.left < 0 {
		return 0, errOverLimit
	}
	return l.w.Write(b)
}

type blocks struct {
	refs  []cadenzafile.Block
	files []media.FileRef
	text  string
	bytes map[string][]byte
}

// addPictures carries a filled block's pictures without adding attachments.
func (b *blocks) addPictures(files []media.FileRef) {
	refs := slices.Concat(files, b.files)
	listed := map[string]bool{"": true}
	for _, f := range refs {
		listed[f.SHA256], listed[f.PreviewSHA256] = true, true
	}
	for _, f := range refs {
		if f.Block == nil {
			continue
		}
		for _, p := range f.Block.Pictures {
			if !listed[p.SHA256] || !listed[p.PreviewSHA256] {
				b.files = append(b.files, p.Ref())
				listed[p.SHA256], listed[p.PreviewSHA256] = true, true
			}
		}
	}
}

// blockFile is how the file holds one filled template: its data as sent
// and its view, the template's layout with that data.
type blockFile struct {
	Template string          `json:"template"`
	Data     json.RawMessage `json:"data"`
	View     json.RawMessage `json:"view"`
}

// blockFiles turns each filled template into a JSON file and lists the
// files they point to, so the .cadenza file carries their bytes too.
func blockFiles(bs []library.ExportedBlock) (blocks, error) {
	out := blocks{bytes: map[string][]byte{}}
	var text []string
	listed := map[string]bool{}
	for _, b := range bs {
		if b.Problem != "" {
			return out, kernel.Invalid("the filled template %q %s, so a file with it could not be opened", b.Template, b.Problem).
				WithFix("export another version")
		}
		data, err := json.Marshal(blockFile{Template: b.Template, Data: b.Data, View: b.View})
		if err != nil {
			return out, kernel.Internal(err, "encode block %d", b.Index+1)
		}
		sum := sha256.Sum256(data)
		ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: media.TypeOctetStream,
			Name: fmt.Sprintf("block-%d-%s.json", b.Index+1, titleslug.Of(b.Template))}
		out.refs = append(out.refs, cadenzafile.Block{Index: b.Index, View: ref})
		out.bytes[ref.SHA256] = data
		for _, f := range b.Files {
			if !listed[f.SHA256] {
				listed[f.SHA256] = true
				out.files = append(out.files, f)
			}
		}
		if t := template.ViewText(b.View); t != "" {
			text = append(text, t)
		}
	}
	out.text = strings.Join(text, "\n")
	return out, nil
}

// source reads a block from memory and any other file from storage.
func (b blocks) source(stored cadenzafile.Source) cadenzafile.Source {
	return func(ctx context.Context, sha string) (io.ReadCloser, error) {
		if d, ok := b.bytes[sha]; ok {
			return io.NopCloser(bytes.NewReader(d)), nil
		}
		return stored(ctx, sha)
	}
}
