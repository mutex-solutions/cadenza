package template

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// A file value is an object with a "file" key. In Local mode the key holds a
// path: {"file": "./shots/after.png"}. In Remote mode it holds a stored
// reference: {"file": {"sha256": "...", "size": 1234, "type": "image/webp", "name": "after.webp"}}.

// wantType is the stored content type a file block asks for, or "" for any.
func wantType(k media.Kind) string {
	switch k {
	case media.KindImage:
		return media.TypeWebP
	case media.KindVideo:
		return media.TypeMP4
	case media.KindWebpage:
		return media.TypeHTML
	}
	return ""
}

// fits reports whether a stored file of this type can fill a block that wants
// k. An image is WebP, or the PNG of an account that keeps pictures sharp.
func fits(k media.Kind, contentType string) bool {
	want := wantType(k)
	return want == "" || contentType == want || (k == media.KindImage && contentType == media.TypePNG)
}

// target is the "file" part of a file value in the current mode.
func (c *checker) target(want media.Kind) string {
	if c.mode == Remote {
		typ := wantType(want)
		if typ == "" {
			typ = "<type>"
		}
		return fmt.Sprintf(`{"sha256": "<hex>", "size": <bytes>, "type": "%s", "name": "<name>"}`, typ)
	}
	return `"<path>"`
}

func (c *checker) fileShape(want media.Kind) string {
	return fmt.Sprintf(`{"file": %s}`, c.target(want))
}

func (c *checker) galleryShape() string {
	return fmt.Sprintf(`[{"file": %s, "alt": "What it shows", "caption": "Home screen"}]`, c.target(media.KindImage))
}

func (c *checker) compareShape() string {
	f := c.fileShape(media.KindImage)
	return fmt.Sprintf(`{"before": %s, "after": %s, "caption": "..."}`, f, f)
}

// fileValue checks {"file": ...} for block b (image, video, webpage, file)
// and returns the normalized {"file": target}. A picture may also have "alt":
// what it shows, for a reader who can't see it.
func (c *checker) fileValue(where string, v any, b Block) any {
	want := specs[b].want
	shape := c.fileShape(want)
	fields := []string{"file"}
	if b == BlockImage {
		fields = append(fields, "alt")
	}
	m, ok := c.obj(where, v, specs[b].noun, shape, fields...)
	if !ok {
		return nil
	}
	f, ok := c.field(m, where, "file", shape)
	if !ok {
		return nil
	}
	t := c.fileTarget(where, f, b)
	if t == nil {
		return nil
	}
	out := map[string]any{"file": t}
	if b == BlockImage {
		c.optStr(m, out, where, "alt")
	}
	return out
}

// fileTarget checks the inside of a file value: a path or a stored reference,
// depending on the mode. It records what it finds in c.res.
func (c *checker) fileTarget(where string, v any, b Block) any {
	want := specs[b].want
	switch x := v.(type) {
	case string:
		if c.mode == Remote {
			c.add(where+" is a local path; the server needs a stored file",
				"upload the file first (the cadenza CLI does this) and pass "+c.fileShape(want))
			return nil
		}
		return c.localPath(where, x, b)
	case map[string]any:
		if c.mode == Local {
			c.add(where+" holds a stored file reference; here a local path is expected",
				`pass {"file": "<path>"}`)
			return nil
		}
		return c.storedRef(where, x, b)
	}
	c.need(where, specs[b].noun, c.fileShape(want))
	return nil
}

func (c *checker) localPath(where, p string, b Block) any {
	switch {
	case strings.TrimSpace(p) == "":
		c.add(where+" has an empty file path", `pass {"file": "<path>"}`)
	case strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://"):
		c.add(fmt.Sprintf("%s has a URL, not a file: %q", where, p), "download it and pass the local path")
	case strings.ContainsRune(p, 0) || len(p) > MaxPathChars:
		c.add(where+" has a file path that is not allowed", "pass a normal path to a local file")
	default:
		c.res.Paths = append(c.res.Paths, LocalFile{Path: p, Slot: c.slot, Block: b, Want: specs[b].want})
		return p
	}
	return nil
}

func (c *checker) storedRef(where string, m map[string]any, b Block) any {
	want := specs[b].want
	raw, _ := json.Marshal(m) // m came from decodeJSON, so it always encodes
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var ref media.FileRef
	if err := dec.Decode(&ref); err != nil {
		c.add(where+" has a bad file reference", "pass "+c.fileShape(want))
		return nil
	}
	if ref.Block != nil {
		c.add(where+" includes a block record", "send a file or fill the block by name")
		return nil
	}
	ref = ref.Stored()
	if err := ref.Validate(); err != nil {
		var ke *kernel.Error
		fix := "upload the file again and pass the reference the server returned"
		msg := err.Error()
		if errors.As(err, &ke) {
			msg = ke.Msg
			if ke.Fix != "" {
				fix = ke.Fix
			}
		}
		c.add(where+": "+msg, fix)
		return nil
	}
	if !fits(want, ref.Type) {
		types := wantType(want)
		if want == media.KindImage {
			types += " or " + media.TypePNG
		}
		c.add(fmt.Sprintf("%s needs %s (%s), but file %q is %s", where, specs[b].noun, types, ref.Name, ref.Type),
			convertFix(want))
		return nil
	}
	c.res.Refs = append(c.res.Refs, ref)
	return ref
}

func convertFix(want media.Kind) string {
	switch want {
	case media.KindImage:
		return "convert it to WebP or PNG and upload again"
	case media.KindVideo:
		return "convert it to MP4 (H.264) and upload again; the cadenza CLI does this when ffmpeg is installed"
	default:
		return "pass one self-contained HTML file"
	}
}

// ReplacePaths swaps local paths for stored references after upload: in every
// slot but those whose block shows no files, each {"file": "<path>"} whose
// path is a key of refs becomes {"file": {<ref>}}. Paths not in refs are left
// alone, so a later Remote validation reports them. Numbers keep their exact
// text; object keys come out sorted.
func (d Definition) ReplacePaths(data json.RawMessage, refs map[string]media.FileRef) (json.RawMessage, error) {
	v, err := decodeJSON(data)
	if err != nil {
		return nil, kernel.Invalid("data is not valid JSON: %s", err.Error()).WithFix("pass one JSON object keyed by slot name")
	}
	if slots, ok := v.(map[string]any); ok {
		noFiles := map[string]any{}
		for _, s := range d.Slots {
			if val, ok := slots[s.Name]; ok && !s.Block.mayShowFiles() {
				noFiles[s.Name] = val
				delete(slots, s.Name)
			}
		}
		replace(slots, refs)
		maps.Copy(slots, noFiles)
	}
	out, err := encode(v)
	if err != nil {
		return nil, kernel.Internal(err, "template: encoding data")
	}
	return out, nil
}

// WithoutAlt is data, of a template or a layout, without the descriptions of
// its pictures, for a server from before them, and whether it had any.
func (d Definition) WithoutAlt(data json.RawMessage) (json.RawMessage, bool, error) {
	v, err := decodeJSON(data)
	if err != nil {
		return nil, false, kernel.Internal(err, "template: decoding checked data")
	}
	had := false
	eachLayoutBlock(v, func(b Block, m map[string]any) { had = dropAlt(b, m["value"]) || had })
	slots, _ := v.(map[string]any)
	for _, s := range d.Slots {
		had = dropAlt(s.Block, slots[s.Name]) || had
	}
	if !had {
		return data, false, nil
	}
	out, err := encode(v)
	if err != nil {
		return nil, false, kernel.Internal(err, "template: encoding data")
	}
	return out, true, nil
}

// dropAlt drops "alt" from the pictures in a block's value, and says whether
// there was one.
func dropAlt(b Block, v any) bool {
	var pictures []any
	switch b {
	case BlockImage:
		pictures = []any{v}
	case BlockGallery:
		pictures, _ = v.([]any)
	case BlockCompare:
		m, _ := v.(map[string]any)
		pictures = []any{m["before"], m["after"]}
	}
	had := false
	for _, p := range pictures {
		m, _ := p.(map[string]any)
		if _, ok := m["alt"]; ok {
			delete(m, "alt")
			had = true
		}
	}
	return had
}

func replace(v any, refs map[string]media.FileRef) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if p, ok := val.(string); ok && k == "file" {
				if ref, ok := refs[p]; ok {
					x[k] = ref
				}
				continue
			}
			x[k] = replace(val, refs)
		}
	case []any:
		for i, val := range x {
			x[i] = replace(val, refs)
		}
	}
	return v
}
