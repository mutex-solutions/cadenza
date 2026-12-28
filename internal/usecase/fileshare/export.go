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
	blocks, err := blockFiles(ex.Blocks)
	if err != nil {
		return ExportFileOutput{}, err
	}
	m := cadenzafile.Manifest{CreatedAt: kernel.Millis(s.d.Clock.Now()), Sender: cadenzafile.Sender{Name: name},
		Artifact: cadenzafile.Artifact{Lang: ex.Lang, ID: ex.ID, Title: ex.Title, Kind: ex.Kind, Version: ex.Version, Files: ex.Files,
			Blocks: blocks.refs, BlockFiles: blocks.files}}
	stored := func(ctx context.Context, sha string) (io.ReadCloser, error) { return s.d.Files.Open(ctx, owner, sha) }
	ref, err := s.pack(ctx, owner, s.accountKey(owner), m, cadenzafile.Content{Body: ex.Body, Text: blocks.text}, blocks.source(stored))
	if err != nil {
		return ExportFileOutput{}, err
	}
	ref.Name = titleslug.Of(ex.Title) + cadenzafile.Ext
	if err := s.adoptOne(ctx, owner, ref); err != nil {
		return ExportFileOutput{}, err
	}
	link, err := s.d.Files.DownloadURL(ctx, owner, ref.SHA256, ref.Name)
	if err != nil {
		return ExportFileOutput{}, err
	}
	return ExportFileOutput{File: ref, URL: link.URL, SenderName: name, Version: ex.Version, Note: ExportFileNote}, nil
}

// adoptOne records a file just written; refused, its bytes go again.
func (s *Service) adoptOne(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) error {
	if err := s.d.Files.Adopt(ctx, owner, []media.FileRef{ref}); err != nil {
		return errors.Join(err, s.dropFiles(ctx, []string{ref.SHA256}))
	}
	return nil
}

// pack writes the file to a temporary file while hashing it, charges its
// size against the owner's storage quota, then stores it.
func (s *Service) pack(ctx context.Context, owner kernel.OwnerID, key ed25519.PrivateKey, m cadenzafile.Manifest, c cadenzafile.Content,
	src cadenzafile.Source) (media.FileRef, error) {
	tmp, err := s.tempFile("export-*" + cadenzafile.Ext)
	if err != nil {
		return media.FileRef{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	if err := cadenzafile.Write(ctx, io.MultiWriter(tmp, h), m, c, key, src); err != nil {
		return media.FileRef{}, err
	}
	size, err := tmp.Seek(0, io.SeekCurrent)
	if err != nil {
		return media.FileRef{}, err
	}
	ref := media.FileRef{SHA256: hex.EncodeToString(h.Sum(nil)), Size: size, Type: media.TypeOctetStream}
	if size > media.MaxBytes(ref.Type) {
		return media.FileRef{}, kernel.Invalid("the file would be %s; the limit is %s", media.HumanSize(size),
			media.HumanSize(media.MaxBytes(ref.Type))).WithFix("export an artifact with smaller files")
	}
	if s.d.Quota != nil {
		if err := s.d.Quota.AllowBytes(ctx, owner, size); err != nil {
			return media.FileRef{}, err
		}
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return media.FileRef{}, err
	}
	return ref, s.d.Blobs.WriteBlob(ctx, ref.SHA256, size, tmp)
}

type blocks struct {
	refs  []cadenzafile.Block
	files []media.FileRef
	text  string
	bytes map[string][]byte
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
			if !slices.ContainsFunc(out.files, func(o media.FileRef) bool { return o.SHA256 == f.SHA256 }) {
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
