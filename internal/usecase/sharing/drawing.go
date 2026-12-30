package sharing

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/drawing"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// forHost strips metadata from uploads and sends related files only for
// drawings and templates the host supports.
func (s *Service) forHost(ctx context.Context, c Conn, snap *library.Snapshot) ([]media.FileRef, []int, error) {
	if snap.Kind != librarydomain.KindPage && snap.Kind != librarydomain.KindDrawing && !slices.ContainsFunc(snap.Files, func(f media.FileRef) bool { return f.Block != nil || f.Drawing != nil }) {
		return snap.Files, nil, nil
	}
	var can ShareHostCan
	if remote, ok := s.remote(c).(PageRemote); ok {
		var err error
		can, err = remote.Can(ctx, c)
		if err != nil {
			return nil, nil, err
		}
	}
	if err := adaptSnapshot(snap, can); err != nil {
		return nil, nil, err
	}
	refs, needSize := hostFiles(snap.Files, can)
	return refs, needSize, nil
}

func hostFiles(files []media.FileRef, can ShareHostCan) ([]media.FileRef, []int) {
	var refs []media.FileRef
	var needSize []int
	seen := map[string]bool{}
	for _, f := range files {
		related := f.Related()
		send := f.Drawing != nil && can.Drawings || f.Block != nil && can.Templates
		f.Block = nil
		f.Drawing = nil
		refs = append(refs, f)
		seen[f.SHA256] = true
		if send {
			for _, im := range related {
				if seen[im.SHA256] {
					continue
				}
				seen[im.SHA256] = true
				if im.Size == 0 {
					needSize = append(needSize, len(refs))
				}
				refs = append(refs, im)
			}
		}
	}
	return refs, needSize
}

func adaptSnapshot(snap *library.Snapshot, can ShareHostCan) error {
	if !can.Templates {
		if snap.Kind == librarydomain.KindPage {
			snap.Kind = librarydomain.KindPost
		}
		snap.Post.Attachments = slices.Clone(snap.Post.Attachments)
		for i, a := range snap.Post.Attachments {
			if a.File != nil {
				f := *a.File
				f.Block = nil
				snap.Post.Attachments[i].File = &f
			} else if len(a.Data) != 0 {
				view, err := template.WithoutBlocks(a.Data)
				if err != nil {
					return err
				}
				snap.Post.Attachments[i].Data = view
			}
		}
	}
	if !can.Drawings {
		if snap.Kind == librarydomain.KindDrawing {
			snap.Kind = librarydomain.KindUpload
		}
		snap.Post.Attachments = slices.Clone(snap.Post.Attachments)
		for i, a := range snap.Post.Attachments {
			if a.File != nil {
				f := *a.File
				f.Drawing = nil
				snap.Post.Attachments[i].File = &f
			}
		}
	}
	return nil
}

// checkCopyScenes lets a copy make the server read one scene and its two
// pictures, however often it is attached. A scene without pictures is read
// only in a drawing; elsewhere it is a file like any other.
func checkCopyScenes(c CopyContent) error {
	var scene *media.FileRef
	for _, a := range c.Post.Attachments {
		f := a.File
		if f == nil || f.Drawing == nil && (c.Kind != librarydomain.KindDrawing || f.Type != media.TypeOctetStream || !drawing.SceneName(f.Name)) {
			continue
		}
		if scene != nil && !sameScene(scene, f) {
			return kernel.Invalid("a copy can have only one drawing scene").WithFix("send each drawing in a separate copy")
		}
		if scene == nil || scene.Drawing == nil {
			scene = f
		}
	}
	return nil
}

// sameScene reports whether b is the scene of a with no other pictures.
func sameScene(a, b *media.FileRef) bool {
	return a.SHA256 == b.SHA256 && (a.Drawing == nil || b.Drawing == nil ||
		a.Drawing.SVG == b.Drawing.SVG && a.Drawing.SVGDark == b.Drawing.SVGDark)
}

func (s *Service) confirmCopy(ctx context.Context, owner kernel.OwnerID, c CopyContent) error {
	if err := checkCopyScenes(c); err != nil {
		return err
	}
	pictures := map[string]bool{}
	for _, a := range c.Post.Attachments {
		if f := a.File; f != nil && (f.Type == media.TypePNG || f.Type == media.TypeWebP) {
			pictures[f.SHA256] = true
		}
	}
	scenes := map[string][]string{}
	vectors := map[string]bool{}
	for _, a := range c.Post.Attachments {
		if a.File == nil || a.File.Drawing == nil {
			continue
		}
		d := a.File.Drawing
		inside, err := checkDrawingPictures(d, pictures)
		if err != nil {
			return err
		}
		// A photo must be present in every attachment of the same scene.
		h := a.File.SHA256
		if previous, ok := scenes[h]; ok {
			inside = slices.DeleteFunc(inside, func(id string) bool { return !slices.Contains(previous, id) })
		}
		scenes[h] = inside
		for _, id := range []string{d.SVG, d.SVGDark} {
			if id != "" {
				vectors[id] = true
			}
		}
	}
	read, err := s.d.Files.ConfirmCopy(ctx, owner, copyFiles(c))
	if err != nil {
		return err
	}
	if err := checkUnopened(ctx, read, c, scenes); err != nil {
		return err
	}
	return readDrawings(ctx, read, scenes, vectors)
}

// checkUnopened checks the shapes of a drawing an agent made and nobody has
// opened yet. It comes without pictures, so nothing else about it is known.
func checkUnopened(ctx context.Context, read files.CopyReader, c CopyContent, known map[string][]string) error {
	if c.Kind != librarydomain.KindDrawing {
		return nil
	}
	checked := make(map[string]bool)
	for _, a := range c.Post.Attachments {
		f := a.File
		if f == nil || f.Type != media.TypeOctetStream || !drawing.SceneName(f.Name) {
			continue
		}
		if _, ok := known[f.SHA256]; ok || checked[f.SHA256] {
			continue
		}
		checked[f.SHA256] = true
		b, err := read(ctx, f.SHA256, drawing.MaxScene)
		if err != nil {
			return err
		}
		scene, err := drawing.Read(b)
		if err != nil {
			return err
		}
		if err = scene.CheckShapes(); err != nil {
			return err
		}
	}
	return nil
}

func readDrawings(ctx context.Context, read files.CopyReader, scenes map[string][]string, vectors map[string]bool) error {
	for h, inside := range scenes {
		b, err := read(ctx, h, drawing.MaxScene)
		if err != nil {
			return err
		}
		if err = drawing.Check(b, inside); err != nil {
			return err
		}
	}
	for h := range vectors {
		b, err := read(ctx, h, drawing.MaxSVG)
		if err != nil {
			return err
		}
		if err = drawing.CheckSVG(b); err != nil {
			return err
		}
	}
	return nil
}

func checkDrawingPictures(d *media.DrawingPictures, pictures map[string]bool) ([]string, error) {
	if d.PNG != "" && (!media.ValidSHA256(d.PNG) || !pictures[d.PNG]) {
		return nil, kernel.Invalid("expected the attached drawing picture")
	}
	if d.Shapes < 0 || d.Shapes > drawing.MaxShapes || len(d.Box) != 0 && (len(d.Box) != 4 || d.Box[2] <= 0 || d.Box[3] <= 0) {
		return nil, kernel.Invalid("check the drawing size and shape count")
	}
	if len(d.Inside) > drawing.MaxImages {
		return nil, drawing.TooManyPictures(len(d.Inside))
	}
	var inside []string
	for _, im := range d.Inside {
		if err := im.Ref().Validate(); err != nil {
			return nil, err
		}
		if media.KindOf(im.Type) != media.KindImage {
			return nil, kernel.Invalid("expected a picture")
		}
		inside = append(inside, im.SHA256)
	}
	return inside, nil
}
