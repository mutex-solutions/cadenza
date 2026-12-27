package sharing

import (
	"context"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/drawing"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// forHost strips drawing metadata from upload requests. Only a host that
// advertises drawings receives the extra files and the full post.
func (s *Service) forHost(ctx context.Context, owner kernel.OwnerID, c Conn, snap *library.Snapshot) ([]media.FileRef, error) {
	if snap.Kind != librarydomain.KindPage && snap.Kind != librarydomain.KindDrawing && !slices.ContainsFunc(snap.Files, func(f media.FileRef) bool { return f.Block != nil || f.Drawing != nil }) {
		return snap.Files, nil
	}
	var can ShareHostCan
	if remote, ok := s.remote(c).(PageRemote); ok {
		var err error
		can, err = remote.Can(ctx, c)
		if err != nil {
			return nil, err
		}
	}
	if err := adaptSnapshot(snap, can); err != nil {
		return nil, err
	}
	return s.hostFiles(ctx, owner, snap.Files, can)
}

func (s *Service) hostFiles(ctx context.Context, owner kernel.OwnerID, files []media.FileRef, can ShareHostCan) ([]media.FileRef, error) {
	var refs []media.FileRef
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
					size, err := s.d.Files.StoredSize(ctx, owner, im.SHA256)
					if err != nil {
						return nil, err
					}
					im.Size = size
				}
				refs = append(refs, im)
			}
		}
	}
	return refs, nil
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

func (s *Service) confirmCopy(ctx context.Context, owner kernel.OwnerID, c CopyContent) error {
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
	refs := copyFiles(c)
	if err := s.d.Files.Confirm(ctx, owner, refs); err != nil {
		return err
	}
	if err := s.checkUnopened(ctx, owner, c, scenes); err != nil {
		return err
	}
	return s.readDrawings(ctx, owner, scenes, vectors)
}

// checkUnopened checks the shapes of a drawing an agent made and nobody has
// opened yet. It comes without pictures, so nothing else about it is known.
func (s *Service) checkUnopened(ctx context.Context, owner kernel.OwnerID, c CopyContent, known map[string][]string) error {
	if c.Kind != librarydomain.KindDrawing {
		return nil
	}
	for _, a := range c.Post.Attachments {
		f := a.File
		if f == nil || f.Type != media.TypeOctetStream || !strings.HasSuffix(strings.ToLower(f.Name), ".excalidraw") {
			continue
		}
		if _, ok := known[f.SHA256]; ok {
			continue
		}
		b, err := s.d.Files.Read(ctx, owner, f.SHA256, drawing.MaxScene)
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

func (s *Service) readDrawings(ctx context.Context, owner kernel.OwnerID, scenes map[string][]string, vectors map[string]bool) error {
	for h, inside := range scenes {
		b, err := s.d.Files.Read(ctx, owner, h, drawing.MaxScene)
		if err != nil {
			return err
		}
		if err = drawing.Check(b, inside); err != nil {
			return err
		}
	}
	for h := range vectors {
		b, err := s.d.Files.Read(ctx, owner, h, drawing.MaxSVG)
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
