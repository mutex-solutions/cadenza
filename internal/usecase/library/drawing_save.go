package library

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/drawing"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// DrawingInput describes a scene and the files uploaded for it.
type DrawingInput struct {
	File, PNG, SVG, SVGDark media.FileRef
	Box                     []float64
	Inside                  []media.FileRef
	BaseVersion             int
	SaveID                  string
}

func (in DrawingInput) refs(pictures bool) ([]media.FileRef, error) {
	if err := in.checkViews(); err != nil {
		return nil, err
	}
	refs := []media.FileRef{in.PNG, in.SVG, in.SVGDark}
	for _, f := range refs[1:] {
		if f.Type != media.TypeOctetStream || f.PreviewSHA256 != "" {
			return nil, kernel.Invalid("upload SVG as plain bytes")
		}
	}
	if !pictures {
		if !sceneFile(in.File) {
			return nil, kernel.Invalid("expected an .excalidraw file")
		}
		refs = append(refs, in.File)
		for _, f := range in.Inside {
			if media.KindOf(f.Type) != media.KindImage {
				return nil, kernel.Invalid("only pictures go inside drawings")
			}
			refs = append(refs, f)
		}
	}
	for _, f := range refs {
		if err := f.Validate(); err != nil {
			return nil, err
		}
	}
	return refs, nil
}

func sceneFile(f media.FileRef) bool {
	return f.Type == media.TypeOctetStream && drawing.SceneName(f.Name) && f.PreviewSHA256 == ""
}

func (s *Service) checkPictures(ctx context.Context, in DrawingInput, d *media.DrawingPictures) error {
	for i, svg := range []media.FileRef{in.SVG, in.SVGDark} {
		if i == 1 && svg.SHA256 == in.SVG.SHA256 {
			continue
		}
		b, err := s.files.ReadConfirmed(ctx, svg, drawing.MaxSVG)
		if err != nil {
			return err
		}
		if err = drawing.CheckSVG(b); err != nil {
			return err
		}
	}
	d.SVG, d.SVGDark, d.PNG, d.Box = in.SVG.SHA256, in.SVGDark.SHA256, in.PNG.SHA256, in.Box
	return nil
}

func (s *Service) checkDrawing(ctx context.Context, in DrawingInput) ([]media.FileRef, string, error) {
	b, err := s.files.ReadConfirmed(ctx, in.File, drawing.MaxScene)
	if err != nil {
		return nil, "", err
	}
	scene, err := drawing.Read(b)
	if err != nil {
		return nil, "", err
	}
	if err = scene.Check(hashes(in.Inside)); err != nil {
		return nil, "", err
	}
	d := &media.DrawingPictures{Shapes: scene.Count()}
	for _, f := range in.Inside {
		d.Inside = append(d.Inside, f.DrawingImage())
	}
	if err = s.checkPictures(ctx, in, d); err != nil {
		return nil, "", err
	}
	in.File.Drawing = d
	return []media.FileRef{in.PNG, in.File}, scene.Words(), nil
}

// NewDrawing publishes the first version with the chosen audience; one
// without a choice starts as a new note does.
func (s *Service) NewDrawing(ctx context.Context, owner kernel.OwnerID, up UploadArtifactInput, in DrawingInput) (PublishOutput, error) {
	refs, err := in.refs(false)
	if err != nil {
		return PublishOutput{}, err
	}
	up.Files = refs
	return s.upload(ctx, owner, s.asNewNote(ctx, owner, up), &in, nil)
}

func drawingStale(id string) error {
	return kernel.Conflict("the drawing changed").WithReason(kernel.ReasonStale).WithArtifact(id).WithFix("open the latest version and try again")
}

// SaveDrawing adds a version by the owner or a person invited to edit.
func (s *Service) SaveDrawing(ctx context.Context, x Reach, in DrawingInput) (NoteSaved, error) {
	var out NoteSaved
	refs, err := in.saveRefs(x)
	if err != nil {
		return out, err
	}
	if err := s.staleDrawingBefore(ctx, x, in); err != nil {
		return out, err
	}
	added, err := s.newDrawingFiles(ctx, x, refs)
	if err != nil {
		return out, err
	}
	var checked []media.FileRef
	var words string
	prepare := func() error {
		var err error
		checked, words, err = s.checkDrawing(ctx, in)
		return err
	}
	err = s.txAfterFiles(ctx, x, added, prepare, func(r Repo, rec *recorder, record files.RecordFiles) error {
		w, err := s.holdSave(ctx, r, x, nil)
		if err != nil {
			return err
		}
		if w.t.Kind != librarydomain.KindDrawing {
			return kernel.NotFound("drawing not found")
		}
		latest, same, err := in.sameVersion(ctx, r, w.t)
		if err != nil {
			return err
		}
		if same {
			out = NoteSaved{ArtifactID: x.id, PostID: latest.ID, Version: latest.Seq}
			return nil
		}
		if err = record(ctx, r); err != nil {
			return err
		}
		now := s.clock.Now()
		if err = s.countVersion(ctx, r, x, words, now); err != nil {
			return err
		}
		post := &Post{ID: kernel.NewID("p"), Author: x.author(), Title: w.t.Title, CreatedAt: now, Attachments: version{files: checked}.attachments()}
		text, html := latest.besideDrawing()
		post.saysOfDrawing(text, html, words)
		if in.SaveID != "" && !x.Owned() {
			post.RetryID = "note:" + post.ID + ":" + in.SaveID
		}
		err = s.addDrawing(ctx, r, rec, w, post, checked)
		if err != nil {
			return err
		}
		out = NoteSaved{ArtifactID: x.id, PostID: post.ID, Version: post.Seq}
		return w.wrote(ctx, r, now)
	})
	return out, err
}

// staleDrawingBefore refuses a stale save before its files are read; it is
// decided again when the save is stored. One made from the version the caller
// was let in to needs no other read.
func (s *Service) staleDrawingBefore(ctx context.Context, x Reach, in DrawingInput) error {
	if x.readThread != nil && in.BaseVersion == x.readThread.Version() {
		return nil
	}
	t, err := s.store.GetThread(ctx, x.owner, x.id)
	if err != nil || t.Kind != librarydomain.KindDrawing || in.BaseVersion == t.Version() {
		return err
	}
	_, _, err = in.sameVersion(ctx, s.store, t)
	return err
}

// DrawingPictures fills in missing pictures once, with the artifact locked.
func (s *Service) DrawingPictures(ctx context.Context, x Reach, in DrawingInput) error {
	if x.Agent() {
		return kernel.NotFound("drawing not found")
	}
	refs, err := in.refs(true)
	if err != nil {
		return err
	}
	used := withPreviews(refs)
	var scene media.FileRef
	prepare := func() error {
		_, f, err := pictureVersion(ctx, s.store, x, in.BaseVersion)
		if err != nil {
			return err
		}
		scene = f
		return s.fillPictures(ctx, in, &scene)
	}
	return s.txAfterFiles(ctx, x, used, prepare, func(r Repo, rec *recorder, record files.RecordFiles) error {
		w, err := s.holdSave(ctx, r, x, nil)
		if err != nil {
			return err
		}
		p, f, err := pictureVersion(ctx, r, x, in.BaseVersion)
		if err != nil {
			return err
		}
		// One opened from a file is an upload whose scene Import marked.
		if w.t.Kind != librarydomain.KindDrawing && (w.t.Kind != librarydomain.KindUpload || f.Drawing == nil) {
			return kernel.NotFound("drawing not found")
		}
		if f.SHA256 != scene.SHA256 {
			return drawingStale(x.id)
		}
		if err = record(ctx, r); err != nil {
			return err
		}
		if err = keepFiles(ctx, r, x.owner, used); err != nil {
			return err
		}
		p.Attachments = version{files: []media.FileRef{in.PNG, scene}}.attachments()
		p.Files = hashes(used)
		return r.AddDrawingPictures(ctx, p)
	})
}

func pictureVersion(ctx context.Context, r Repo, x Reach, seq int) (*Post, media.FileRef, error) {
	posts, err := r.ListPosts(ctx, x.owner, x.id)
	if err != nil {
		return nil, media.FileRef{}, err
	}
	for i := range posts {
		p := &posts[i]
		if p.Seq != seq {
			continue
		}
		at := attachedFiles(*p)
		if len(at) != 1 || !sceneFile(at[0]) {
			return nil, media.FileRef{}, kernel.Conflict("the drawing already has pictures")
		}
		return p, at[0], nil
	}
	return nil, media.FileRef{}, kernel.NotFound("version not found")
}

// A note may include a self-contained scene. It cannot grant access to
// files named inside the scene. Only new files are checked: a drawing the note
// had before was when it came, and one from a server that took shapes the
// editor can't open must not stop the words from being saved.
func (s *Service) checkNoteDrawings(ctx context.Context, fresh []media.FileRef) error {
	seen := map[string]bool{}
	for _, f := range fresh {
		if !sceneFile(f) || seen[f.SHA256] {
			continue
		}
		seen[f.SHA256] = true
		b, err := s.files.ReadConfirmed(ctx, f, drawing.MaxScene)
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
		if err = scene.CheckPictures(nil); err != nil {
			return err
		}
	}
	return nil
}

func (in DrawingInput) checkViews() error {
	if len(in.Inside) > drawing.MaxImages {
		return drawing.TooManyPictures(len(in.Inside))
	}
	if len(in.Box) != 4 || in.Box[2] <= 0 || in.Box[3] <= 0 {
		return kernel.Invalid("check the drawing size")
	}
	if in.PNG.Type != media.TypePNG && in.PNG.Type != media.TypeWebP || max(in.PNG.Width, in.PNG.Height) > media.MaxImageSide {
		return kernel.Invalid("use a PNG or WebP up to 2560 pixels")
	}
	if drawing.SceneName(in.PNG.Name) {
		return kernel.Invalid("the picture of a drawing can't be named like its scene, %q", in.PNG.Name).WithFix("name it drawing.png")
	}
	return nil
}

func (s *Service) newDrawingFiles(ctx context.Context, x Reach, refs []media.FileRef) ([]media.FileRef, error) {
	added := withPreviews(refs)
	if !x.Owned() {
		latest, err := s.store.LatestPost(ctx, x.owner, x.id)
		if err != nil {
			return nil, err
		}
		known := withPreviews(attachedFiles(*latest))
		added = slices.DeleteFunc(added, func(f media.FileRef) bool {
			return slices.ContainsFunc(known, func(k media.FileRef) bool { return k.SHA256 == f.SHA256 && k.Type == f.Type && k.Size == f.Size })
		})
	}
	return added, nil
}

func (s *Service) addDrawing(ctx context.Context, r Repo, rec *recorder, w held, post *Post, refs []media.FileRef) error {
	if w.t.OwnerMade() {
		return s.addSaved(ctx, r, rec, w, post, refs)
	}
	seq, err := w.t.AddPost(post.CreatedAt)
	if err != nil {
		return err
	}
	post.Seq = seq
	if err = r.UpdateThread(ctx, w.t); err != nil {
		return err
	}
	return rec.addOwnerPost(ctx, w.t, post, withPreviews(refs), w.by.actor())
}

func (in DrawingInput) saveRefs(x Reach) ([]media.FileRef, error) {
	if x.Agent() {
		return nil, kernel.NotFound("drawing not found")
	}
	if in.BaseVersion < 1 || in.SaveID != "" && !sendIDForm.MatchString(in.SaveID) {
		return nil, kernel.Invalid("check the version and save id")
	}
	return in.refs(false)
}

// sameVersion is the latest version, and whether it has this drawing already.
func (in DrawingInput) sameVersion(ctx context.Context, r Repo, t *Thread) (*Post, bool, error) {
	latest, err := latestPost(ctx, r, t)
	if err != nil {
		return nil, false, err
	}
	old := attachedFiles(*latest)
	if len(old) > 0 && old[len(old)-1].SHA256 == in.File.SHA256 {
		return latest, true, nil
	}
	if in.BaseVersion != t.Version() {
		return nil, false, drawingStale(t.ID)
	}
	return latest, false, nil
}

func (s *Service) fillPictures(ctx context.Context, in DrawingInput, f *media.FileRef) error {
	if f.Drawing == nil {
		b, err := s.files.ReadConfirmed(ctx, *f, drawing.MaxScene)
		if err != nil {
			return err
		}
		scene, err := drawing.Read(b)
		if err != nil {
			return err
		}
		f.Drawing = &media.DrawingPictures{Shapes: scene.Count()}
	}
	d := *f.Drawing
	f.Drawing = &d
	return s.checkPictures(ctx, in, f.Drawing)
}
