package cadenzafile

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Source opens a stored file's bytes by SHA-256.
type Source func(ctx context.Context, sha256 string) (io.ReadCloser, error)

// Content is what an artifact says: its text, and its filled templates as
// plain text, which only the readable page shows.
type Content struct{ Body, Text string }

// Write packs one artifact into w, signed with key: m's Format, Content
// and Sender.Key are filled in here. Every file m.Artifact names, and its
// preview, is read from src.
func Write(ctx context.Context, w io.Writer, m Manifest, c Content, key ed25519.PrivateKey, src Source) error {
	sum := sha256.Sum256([]byte(c.Body))
	m.Format, m.Content = FormatVersion, hex.EncodeToString(sum[:])
	m.Sender.Key = PublicKey(key.Public().(ed25519.PublicKey))
	if m.CreatedAt == 0 {
		m.CreatedAt = time.Now().UnixMilli()
	}
	manifest, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("cadenzafile: encode manifest: %w", err)
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(key, manifest))
	page, err := Page(m, c)
	if err != nil {
		return err
	}
	files := hashes(m.Artifact.packed())
	if n := len(files) + 4; n > DefaultLimits.MaxEntries {
		return kernel.Invalid("the file would hold %d files; the limit is %d", len(files), DefaultLimits.MaxEntries-4).
			WithFix("export an artifact with fewer files")
	}
	z := zip.NewWriter(w)
	for _, e := range []struct {
		name string
		data []byte
	}{{nameManifest, manifest}, {nameSignature, []byte(sig)}, {nameContent, []byte(c.Body)}, {namePage, page}} {
		if err := put(z, e.name, bytes.NewReader(e.data)); err != nil {
			return err
		}
	}
	for _, sha := range files {
		if err := putFile(ctx, z, sha, src); err != nil {
			return err
		}
	}
	return z.Close()
}

func putFile(ctx context.Context, z *zip.Writer, sha string, src Source) error {
	r, err := src(ctx, sha)
	if err != nil {
		return err
	}
	defer r.Close()
	return put(z, filesDir+sha, r)
}

func put(z *zip.Writer, name string, r io.Reader) error {
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Unix(0, 0).UTC()})
	if err != nil {
		return fmt.Errorf("cadenzafile: add %s: %w", name, err)
	}
	if _, err := io.Copy(w, r); err != nil {
		return fmt.Errorf("cadenzafile: write %s: %w", name, err)
	}
	return nil
}

// hashes is every file's SHA-256 and its preview's, once each, in order.
func hashes(files []media.FileRef) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		for _, h := range []string{f.SHA256, f.PreviewSHA256} {
			if h != "" && !seen[h] {
				seen[h] = true
				out = append(out, h)
			}
		}
	}
	return out
}
