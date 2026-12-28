package media

import "slices"

// Related lists the extra files reached through a drawing. The PNG is also
// an attachment; callers that only need hashes can include it here too.
func (f FileRef) Related() []FileRef {
	if f.Block != nil {
		refs := make([]FileRef, len(f.Block.Pictures))
		for i, p := range f.Block.Pictures {
			refs[i] = p.Ref()
		}
		return refs
	}
	d := f.Drawing
	if d == nil {
		return nil
	}
	var refs []FileRef
	for _, h := range []string{d.SVG, d.SVGDark} {
		if h != "" {
			refs = append(refs, FileRef{SHA256: h, Type: TypeOctetStream, Name: "drawing.svg"})
		}
	}
	for _, i := range d.Inside {
		refs = append(refs, i.Ref())
	}
	return refs
}

// Ref returns the ordinary file reference of a picture in a drawing.
func (i DrawingImage) Ref() FileRef {
	return FileRef{SHA256: i.SHA256, Size: i.Size, Type: i.Type, Name: i.Name, PreviewSHA256: i.PreviewSHA256, Width: i.Width, Height: i.Height}
}

// DrawingImage makes an image reference that cannot itself contain drawings.
func (f FileRef) DrawingImage() DrawingImage {
	return DrawingImage{SHA256: f.SHA256, Size: f.Size, Type: f.Type, Name: f.Name, PreviewSHA256: f.PreviewSHA256, Width: f.Width, Height: f.Height}
}

// Hashes are all the hashes f holds: its own, its preview's, and those of the
// pictures of a filled page and of a drawing.
func (f FileRef) Hashes() []string {
	out := []string{f.SHA256, f.PreviewSHA256}
	if f.Drawing != nil {
		out = append(out, f.Drawing.PNG)
	}
	for _, part := range []FileRef{{Block: f.Block}, {Drawing: f.Drawing}} {
		for _, r := range part.Related() {
			out = append(out, r.SHA256, r.PreviewSHA256)
		}
	}
	return slices.DeleteFunc(out, func(h string) bool { return h == "" })
}

// HasHash reports whether a file or one of its pictures has this hash.
func (f FileRef) HasHash(h string) bool {
	if h == "" {
		return false
	}
	if h == f.SHA256 || h == f.PreviewSHA256 {
		return true
	}
	if f.Drawing != nil || f.Block != nil {
		if f.Drawing != nil && h == f.Drawing.PNG {
			return true
		}
		for _, r := range f.Related() {
			if r.HasHash(h) {
				return true
			}
		}
	}
	return false
}
