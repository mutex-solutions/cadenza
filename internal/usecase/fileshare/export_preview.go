package fileshare

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A preview can serve several pictures or itself be an original. Count it
// once in the first case and never leave it out in the second.
func (s *Service) fewerPreviews(ctx context.Context, a cadenzafile.Artifact, write func(map[string]bool) error) error {
	files := slices.Concat(a.Files, a.BlockFiles)
	seen := map[string]bool{"": true}
	for _, f := range files {
		seen[f.SHA256] = true
		for _, part := range f.Related() {
			seen[part.SHA256] = true
		}
	}
	var previews []string
	sizes := map[string]int64{}
	for _, f := range files {
		h := f.PreviewSHA256
		if seen[h] {
			continue
		}
		seen[h] = true
		size, ok, err := s.d.Blobs.Stat(ctx, h)
		if err != nil {
			return err
		}
		if ok {
			sizes[h] = size
			previews = append(previews, h)
		}
	}
	slices.SortStableFunc(previews, func(x, y string) int { return cmp.Compare(sizes[y], sizes[x]) })
	// Search by actual signed ZIP size, without repacking once per picture.
	// The last write must be the smallest omission that fits.
	lo, hi := 1, len(previews)
	for lo <= hi {
		n := (lo + hi) / 2
		drop := make(map[string]bool, n)
		for _, h := range previews[:n] {
			drop[h] = true
		}
		err := write(drop)
		switch {
		case errors.Is(err, errOverLimit):
			lo = n + 1
		case err != nil || n == lo:
			return err
		default:
			hi = n
		}
	}
	return errOverLimit
}

// The reader also finds pictures through filled templates. Update their
// data and views before computing the block hashes and signing the manifest.
func prepareExport(m *cadenzafile.Manifest, templates []library.ExportedBlock, drop map[string]bool) (blocks, error) {
	if len(drop) > 0 {
		m.Artifact.Files = withoutPreviews(m.Artifact.Files, drop)
		templates = slices.Clone(templates)
		for i, t := range templates {
			templates[i].Data = omitPreviews(t.Data, drop)
			templates[i].View = omitPreviews(t.View, drop)
			templates[i].Files = withoutPreviews(t.Files, drop)
		}
	}
	b, err := blockFiles(templates)
	if err != nil {
		return blocks{}, err
	}
	b.addPictures(m.Artifact.Files)
	m.Artifact.Blocks, m.Artifact.BlockFiles = b.refs, b.files
	return b, nil
}

func withoutPreviews(files []media.FileRef, drop map[string]bool) []media.FileRef {
	out := slices.Clone(files)
	for i, f := range out {
		if drop[f.PreviewSHA256] {
			out[i].PreviewSHA256 = ""
		}
		if f.Block != nil {
			b := *f.Block
			b.Data = omitPreviews(b.Data, drop)
			b.Pictures = slices.Clone(b.Pictures)
			for j, p := range b.Pictures {
				if drop[p.PreviewSHA256] {
					b.Pictures[j].PreviewSHA256 = ""
				}
			}
			out[i].Block = &b
		}
	}
	return out
}

func omitPreviews(raw json.RawMessage, drop map[string]bool) json.RawMessage {
	if !bytes.Contains(raw, []byte(`"preview_sha256"`)) {
		return raw
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return raw
	}
	changed := false
	var visit func(any)
	visit = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			h, _ := x["preview_sha256"].(string)
			if _, file := x["sha256"].(string); file && drop[h] {
				delete(x, "preview_sha256")
				changed = true
			}
			for _, child := range x {
				visit(child)
			}
		case []any:
			for _, child := range x {
				visit(child)
			}
		}
	}
	visit(v)
	if !changed {
		return raw
	}
	b, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return b
}
