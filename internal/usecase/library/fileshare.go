package library

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/drawing"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/artifactlang"
	"github.com/mutex-solutions/cadenza/internal/pkg/jsonlist"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Exported is one version of an artifact, as a .cadenza file holds it: its
// text, its files and its filled templates.
type Exported struct {
	ID, Title, Kind, Lang string
	Version               int
	Body                  string
	Files                 []media.FileRef
	Blocks                []ExportedBlock
}

// ExportedBlock is one filled template: its place among the version's
// attachments, its data as sent, its view and the files they point to.
// Problem is why a file with it could not be opened, "" if it could.
type ExportedBlock struct {
	Index      int
	Template   string
	Data, View json.RawMessage
	Files      []media.FileRef
	Problem    string
}

// Export reads one version of an artifact the owner has, theirs or an
// agent's, for a .cadenza file; version 0 is the latest.
func (s *Service) Export(ctx context.Context, owner kernel.OwnerID, id string, version int) (Exported, error) {
	t, err := s.store.GetThread(ctx, owner, id)
	if err != nil {
		return Exported{}, err
	}
	posts, err := s.postsForRead(ctx, t)
	if err != nil {
		return Exported{}, err
	}
	if len(posts) == 0 {
		return Exported{}, kernel.NotFound("%s has nothing published to export", id)
	}
	p := posts[len(posts)-1]
	title := t.Title
	if version != 0 {
		i := slices.IndexFunc(posts, func(p Post) bool { return p.Seq == version })
		if i < 0 {
			return Exported{}, kernel.NotFound("%s has no version %d", id, version).WithFix("pick one of its versions, or leave the version out for the latest")
		}
		p = posts[i]
		if i < len(posts)-1 {
			work, err := s.workPosts(ctx, owner, id, posts)
			if err != nil {
				return Exported{}, err
			}
			title = versionTitle(title, p, work)
		}
	}
	out := Exported{ID: t.ID, Title: title, Kind: t.Kind, Version: p.Seq, Lang: p.Lang, Body: p.Summary}
	return s.exportAttachments(out, p)
}

func (s *Service) exportAttachments(out Exported, p Post) (Exported, error) {
	var photos []media.DrawingImage
	for i, a := range p.Attachments {
		if a.File != nil {
			// Portable files show the PNG, not server-side rendering caches.
			f := *a.File
			if f.Drawing != nil {
				photos = append(photos, f.Drawing.Inside...)
			}
			f.Drawing = nil
			out.Files = append(out.Files, f)
		} else if a.Template != "" {
			_, problem := s.readBlock(a.Data, a.View)
			refs := blockRefs(a.Data, a.View)
			if problem == "" && checkRefs(refs) != nil {
				problem = "points to a file that is not valid"
			}
			// Its place now: a file before it may be gone.
			out.Blocks = append(out.Blocks, ExportedBlock{Index: i, Template: a.Template, Data: a.Data, View: a.View, Files: refs, Problem: problem})
		}
	}
	for _, photo := range photos {
		if !slices.ContainsFunc(out.Files, func(f media.FileRef) bool { return f.SHA256 == photo.SHA256 }) {
			out.Files = append(out.Files, photo.Ref())
		}
	}
	// An opened drawing is a read-only upload. Only a portable drawing
	// could have been imported with more than the ordinary file limit.
	if out.Kind == librarydomain.KindUpload && (openedDrawing(p) || len(out.Files) > MaxAttachments) {
		out.Kind = librarydomain.KindDrawing
	}
	if len(photos) > 0 || len(out.Files) > MaxAttachments {
		if err := CheckPortableFiles(out.Kind, out.Files, len(out.Blocks)); err != nil {
			return Exported{}, err
		}
	}
	return out, nil
}

// CheckPortableFiles refuses more attachments than an artifact from a .cadenza
// file has. Only a drawing's picture and scene can travel in addition to 20 photos.
// Check the layout too: a manifest's kind alone doesn't make it a drawing.
func CheckPortableFiles(kind string, files []media.FileRef, blocks int) error {
	limit := MaxAttachments
	if kind == librarydomain.KindDrawing && blocks == 0 {
		if len(files) >= 2 && (files[0].Type == media.TypePNG || files[0].Type == media.TypeWebP) && sceneWithPhotos(files[1:]) {
			limit = 2 + drawing.MaxImages
		} else if sceneWithPhotos(files) {
			limit = 1 + drawing.MaxImages
		}
	}
	if total := len(files) + blocks; total > limit {
		return kernel.Invalid("at most %d attachments per artifact, got %d", limit, total)
	}
	return checkFileRefs(files)
}

// sceneWithPhotos reports whether files are a drawing's scene and then only the
// photos inside it.
func sceneWithPhotos(files []media.FileRef) bool {
	return len(files) > 0 && sceneFile(files[0]) &&
		!slices.ContainsFunc(files[1:], func(f media.FileRef) bool { return media.KindOf(f.Type) != media.KindImage })
}

// openedDrawing reports whether a version is a drawing that came from a
// .cadenza file without its picture: only Import marks an upload's scene.
func openedDrawing(p Post) bool {
	return slices.ContainsFunc(p.Attachments, func(a Attachment) bool { return a.File != nil && a.File.Drawing != nil })
}

// Imported is an artifact opened from a .cadenza file, its files already
// stored.
type Imported struct {
	Kind   string
	Lang   string
	Title  string
	Body   string // Markdown
	Files  []media.FileRef
	Blocks []ImportedBlock
	// Record, when set, records the files the artifact brings, in the
	// transaction that adds it. Import takes all of its files as checked then.
	Record files.RecordFiles
	// Remember, when set, stores what the server remembers about the artifact,
	// in the same transaction.
	Remember func(ctx context.Context, st ImportSettings, artifactID string) error
	// checked is what CheckImport found, so that Import draws nothing again.
	checked *checkedImport
}

const (
	// maxImportSource is the most text one opened artifact has that is drawn, its
	// Markdown and its filled templates together: more than an artifact of
	// MaxAttachments templates holds, each with the most data one takes and as
	// much again for its labels.
	maxImportSource = MaxAttachments * 2 * template.MaxDocumentBytes
	// maxImportDrawn is the most it takes in the database once drawn. A file
	// has each filled template drawn already, in at most 4 MB, with every < and >
	// written longer than it is stored; that leaves room for the Markdown's own.
	maxImportDrawn = MaxAttachments * 4 * media.MB
)

// unfoldLimits are how many bytes an opened artifact has to draw and once drawn.
type unfoldLimits struct{ source, drawn int }

func (s *Service) unfoldLimits() unfoldLimits {
	if s.unfolds != (unfoldLimits{}) {
		return s.unfolds
	}
	return unfoldLimits{source: maxImportSource, drawn: maxImportDrawn}
}

func errUnfoldsTooLarge() error {
	return kernel.Invalid("the text in this Cadenza file is too large to open here").WithFix("ask the sender to split it into several artifacts")
}

// checkSource refuses more text than an artifact has, before any of it is
// drawn. One that stands in several places counts in each.
func checkSource(in Imported, limit int) error {
	total := len(in.Body)
	for _, b := range in.Blocks {
		source, err := template.WithoutHTML(b.View)
		if err != nil {
			return kernel.Invalid("not a valid Cadenza file: a filled template is unreadable")
		}
		if total += len(source); total > limit {
			return errUnfoldsTooLarge()
		}
	}
	return nil
}

// ImportedBlock is one filled template from the file: its place among the
// artifact's attachments, its data and its view as the sender's server
// made it.
type ImportedBlock struct {
	Index      int
	Data, View json.RawMessage
}

// blockRefs are the files a filled template's data and view point to, once
// each.
func blockRefs(data, view json.RawMessage) []media.FileRef {
	out := template.ViewFiles(view)
	seen := make(map[string]bool, len(out))
	for _, r := range out {
		seen[r.SHA256] = true
	}
	for _, r := range template.DataFiles(view, data) { // names each once
		if !seen[r.SHA256] {
			out = append(out, r)
		}
	}
	return out
}

// importedBlocks turns the file's filled templates into attachments and
// lists the files they point to. Each view's HTML is made again here from
// its Markdown: HTML from the sender's server is never kept.
func (s *Service) importedBlocks(in Imported) ([]Attachment, []media.FileRef, error) {
	total, drawn := len(in.Files)+len(in.Blocks), 0
	var atts []Attachment
	var refs []media.FileRef
	taken := map[int]bool{}
	for _, b := range in.Blocks {
		if b.Index < 0 || b.Index >= total || taken[b.Index] {
			return nil, nil, kernel.Invalid("not a valid Cadenza file: a filled template is out of place")
		}
		taken[b.Index] = true
		att, problem := s.readBlock(b.Data, b.View)
		if problem != "" {
			return nil, nil, kernel.Invalid("not a valid Cadenza file: a filled template %s", problem)
		}
		if drawn += len(att.Data) + len(att.View); drawn > s.unfoldLimits().drawn {
			return nil, nil, errUnfoldsTooLarge()
		}
		att.Index = b.Index
		atts = append(atts, att)
		refs = append(refs, blockRefs(att.Data, att.View)...)
	}
	return atts, refs, checkRefs(refs)
}

// TooManyLists is what is wrong with a filled template that jsonlist.Check
// refuses.
const TooManyLists = "has too many lists, objects or values"

// readBlock is the filled template a .cadenza file holds as data and view, or
// what is wrong with it. An export checks the same, so it never makes a file
// that can't be opened.
func (s *Service) readBlock(data, view json.RawMessage) (a Attachment, problem string) {
	if jsonlist.Check(data) != nil || jsonlist.Check(view) != nil {
		return Attachment{}, TooManyLists
	}
	view, err := template.Rerender(view, s.render)
	if err != nil {
		return Attachment{}, "is unreadable"
	}
	var v template.View
	if err := json.Unmarshal(view, &v); err != nil || v.Template == "" {
		return Attachment{}, "has no name"
	}
	if len(data) > template.MaxDocumentBytes || !json.Valid(data) {
		return Attachment{}, "has unreadable data"
	}
	return Attachment{Template: v.Template, Version: v.Version, Data: data, View: view}, ""
}

// checkRefs requires every file a filled template points to to be well
// formed.
func checkRefs(refs []media.FileRef) error {
	for _, r := range refs {
		if err := r.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// importedDrawing refuses a drawing the editor couldn't open, and returns the
// files as the artifact has them. The photos came beside the scene as ordinary
// files (exportAttachments). Where the picture didn't come, nobody had looked at
// the drawing yet: the scene is marked as one, with its photos inside, so that
// the app draws it at the first look here.
func importedDrawing(ctx context.Context, in Imported, read ReadImported) ([]media.FileRef, error) {
	if in.Kind != librarydomain.KindDrawing {
		return in.Files, nil
	}
	files := in.Files
	for _, f := range in.Files {
		if !sceneFile(f) {
			continue
		}
		b, err := read(ctx, f, drawing.MaxScene)
		if err != nil {
			return nil, err
		}
		scene, err := drawing.Read(b)
		if err != nil {
			return nil, err
		}
		if err = scene.CheckShapes(); err != nil {
			return nil, err
		}
		if len(in.Blocks) > 0 || !sceneWithPhotos(in.Files) {
			continue
		}
		photos := in.Files[1:]
		if scene.CheckPictures(hashes(photos)) != nil {
			continue // it lacks a photo and can't be drawn whole: it stays a file
		}
		f.Drawing = &media.DrawingPictures{Shapes: scene.Count()}
		for _, p := range photos {
			f.Drawing.Inside = append(f.Drawing.Inside, p.DrawingImage())
		}
		files = []media.FileRef{f}
	}
	return files, nil
}

// ReadImported reads one of an Imported's files, of at most limit bytes.
type ReadImported func(ctx context.Context, ref media.FileRef, limit int64) ([]byte, error)

// CheckImport refuses what Import would refuse for what is in it, before any of
// its files is stored: read reads them from where they still are. It returns
// the files the artifact will show, previews and those of its templates
// included, which are exactly those Import confirms, and how many bytes its
// text takes in the database. in is then ready for Import.
func (s *Service) CheckImport(ctx context.Context, in *Imported, read ReadImported) (shown []media.FileRef, text int64, err error) {
	c, err := s.checkImported(*in)
	if err != nil {
		return nil, 0, err
	}
	in.checked = &c
	_, err = importedDrawing(ctx, *in, read)
	return c.confirm, c.text(in.Body), err
}

// checkedImport is an Imported whose words and templates are right.
type checkedImport struct {
	html       string // of its Markdown
	blocks     []Attachment
	blockFiles []media.FileRef
	confirm    []media.FileRef // every file it shows, with previews
}

// text is how many bytes the version takes in the database, with body as its
// Markdown: what the account's usage counts for an opened artifact.
func (c checkedImport) text(body string) int64 {
	n := len(body) + len(c.html)
	for _, b := range c.blocks {
		n += len(b.Data) + len(b.View)
	}
	return int64(n)
}

func (s *Service) checkImported(in Imported) (c checkedImport, err error) {
	if in.checked != nil {
		return *in.checked, nil
	}
	if err := CheckPortableFiles(in.Kind, in.Files, len(in.Blocks)); err != nil {
		return c, err
	}
	if err := artifactlang.Check(in.Lang); err != nil {
		return c, err
	}
	if err := checkText("title", textform.Compose(in.Title), true, MaxTitle); err != nil {
		return c, err
	}
	if err := checkText("text", in.Body, false, MaxCanvasBody); err != nil {
		return c, err
	}
	if err := checkSource(in, s.unfoldLimits().source); err != nil {
		return c, err
	}
	if c.blocks, c.blockFiles, err = s.importedBlocks(in); err != nil {
		return c, err
	}
	render := RenderWithFiles
	if in.Kind == librarydomain.KindCanvas {
		render = NoteHTML
	}
	if c.html = render(s.render, in.Body, in.Files); c.text(in.Body) > int64(s.unfoldLimits().drawn) {
		return c, errUnfoldsTooLarge()
	}
	c.confirm = withPreviews(append(slices.Clone(in.Files), c.blockFiles...))
	return c, nil
}

// Import adds an artifact opened from a .cadenza file as the owner's
// read-only upload: its text rendered like a canvas, its filled templates
// and files attached where they were.
func (s *Service) Import(ctx context.Context, owner kernel.OwnerID, in Imported) (PublishOutput, error) {
	c, err := s.checkImported(in)
	if err != nil {
		return PublishOutput{}, err
	}
	if err := s.RoomForArtifact(ctx, owner); err != nil {
		return PublishOutput{}, err
	}
	if in.Record == nil {
		if err := s.files.Confirm(ctx, owner, c.confirm); err != nil {
			return PublishOutput{}, err
		}
	}
	files, err := importedDrawing(ctx, in, s.files.ReadConfirmed)
	if err != nil {
		return PublishOutput{}, err
	}
	now := s.clock.Now()
	t, err := NewOwnerArtifact(owner, librarydomain.KindUpload, in.Title, now)
	if err != nil {
		return PublishOutput{}, err
	}
	v := version{lang: in.Lang, title: in.Title, body: in.Body, html: c.html, files: files, blocks: c.blocks,
		blockFiles: c.blockFiles, at: now}
	var out PublishOutput
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		if err := r.CheckAccount(ctx, owner); err != nil {
			return err
		}
		if err := s.checkQuota(ctx, r, owner); err != nil {
			return err
		}
		if in.Record != nil {
			if err := in.Record(ctx, r); err != nil {
				return err
			}
		}
		if out, err = s.publishIn(ctx, r, rec, t, true, v); err != nil || in.Remember == nil {
			return err
		}
		return in.Remember(ctx, r, out.ArtifactID)
	})
	return out, err
}
