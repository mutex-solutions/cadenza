package library

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/drawing"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

func singleScene(p *Post) bool {
	return len(p.Attachments) == 1 && p.Attachments[0].File != nil && sceneFile(*p.Attachments[0].File)
}

func (s *Service) agentScene(ctx context.Context, use *fileUse, p *Post) error {
	f := p.Attachments[0].File
	b, err := s.files.ReadAgentUpload(ctx, p.Owner, p.SessionID, *f, use.isFresh(*f), drawing.MaxScene)
	if err != nil {
		return err
	}
	scene, err := drawing.Read(b)
	if err != nil {
		return err
	}
	if err = scene.Check(nil); err != nil {
		return err
	}
	if err = scene.CheckSavable(len(b)); err != nil {
		return err
	}
	if strings.TrimSpace(p.Summary) == "" {
		p.Summary, p.SummaryHTML = "", ""
	} else {
		p.SummaryHTML = withoutPicture(RenderWithFiles(s.render, p.Summary, []media.FileRef{*f}), f.SHA256)
	}
	p.saysOfDrawing(p.Summary, p.SummaryHTML, scene.Words())
	return nil
}

// withoutPicture is a text without the drawing it names: that stands below it.
func withoutPicture(html, sha256 string) string {
	img := regexp.MustCompile(`<img src="` + FileScheme + regexp.QuoteMeta(sha256) + `"[^>]*>`)
	return strings.TrimSpace(strings.ReplaceAll(img.ReplaceAllString(html, ""), "<p></p>", ""))
}

// saysOfDrawing sets the text of a version of a drawing: what somebody wrote
// beside it, or else the words inside it. Beside a text those stay with the
// first file, also when there are none: that is what says the text was given.
func (p *Post) saysOfDrawing(text, html, inside string) {
	p.Summary, p.SummaryHTML = text, html
	if text == "" {
		p.Summary = inside
	} else if data, err := json.Marshal(insideDrawing{Words: &inside}); err == nil {
		p.Attachments[0].Data = data
	}
}

// insideDrawing is the Data of a drawing with a text beside it.
type insideDrawing struct {
	Words *string `json:"drawing_words"`
}

func (a Attachment) insideDrawing() (words string, given bool) {
	var in insideDrawing
	if a.Template != "" || len(a.Data) == 0 || json.Unmarshal(a.Data, &in) != nil || in.Words == nil {
		return "", false
	}
	return *in.Words, true
}

// WordsInside are the words inside a drawing that has a text beside it; ""
// for any other file and for a filled template.
func (a Attachment) WordsInside() string {
	words, _ := a.insideDrawing()
	return words
}

// besideDrawing is what somebody wrote beside this version of a drawing, and
// its HTML without the drawing's own picture; a change of its shapes keeps
// both. The HTML alone doesn't say that a text was given: an account from
// another server has it for the words inside too.
func (p *Post) besideDrawing() (text, html string) {
	files := attachedFiles(*p)
	if len(files) == 0 {
		return "", ""
	}
	if _, given := p.Attachments[0].insideDrawing(); !given {
		return "", ""
	}
	return p.Summary, withoutPicture(p.SummaryHTML, files[len(files)-1].SHA256)
}

// showDrawingWords leaves the versions of a drawing only the HTML of a text
// given beside it.
func showDrawingWords(posts []Post) {
	for i := range posts {
		if slices.ContainsFunc(attachedFiles(posts[i]), sceneFile) {
			_, posts[i].SummaryHTML = posts[i].besideDrawing()
		}
	}
}

func drawingVersion(t *Thread, pl *postPlan) error {
	if !singleScene(pl.post) || pl.question != nil || len(pl.in.Questions) > 0 {
		return kernel.Invalid("post one .excalidraw file to a drawing")
	}
	if pl.in.BaseVersion != t.Version() {
		return drawingStale(t.ID)
	}
	pl.post.Title = t.Title
	return nil
}

// DescribeDrawing lists the shapes of the version an agent opened, with the
// ids Draw takes; it is "" for anything but a drawing. ReadArtifact decided
// that the agent may read c, and so the scene that is part of it.
func (s *Service) DescribeDrawing(ctx context.Context, c ArtifactContent) (string, error) {
	if c.Artifact.Kind != librarydomain.KindDrawing {
		return "", nil
	}
	for _, p := range c.Posts {
		if p.Seq != c.Version {
			continue
		}
		for _, a := range p.Attachments {
			if a.File == nil || !drawing.IsScene(*a.File) {
				continue
			}
			b, err := s.files.ReadConfirmed(ctx, *a.File, drawing.MaxScene)
			if err != nil {
				return "", err
			}
			scene, err := drawing.Read(b)
			if err != nil {
				return "", err
			}
			return scene.Describe(c.Version, a.File.Drawing), nil
		}
	}
	return "", nil
}

// DrawInput changes individual shapes in the named version.
type DrawInput struct {
	BaseVersion int
	Add, Set    []map[string]any
	Remove      []string
}

// retryID names the change, so that the same one on the same version is known
// when the agent sends it again.
func (in DrawInput) retryID(id string) (string, error) {
	b, err := json.Marshal(struct {
		Artifact string           `json:"artifact"`
		Base     int              `json:"base"`
		Add      []map[string]any `json:"add,omitempty"`
		Set      []map[string]any `json:"set,omitempty"`
		Remove   []string         `json:"remove,omitempty"`
	}{id, in.BaseVersion, in.Add, in.Set, in.Remove})
	if err != nil {
		return "", kernel.Invalid("check add, set and remove")
	}
	return fmt.Sprintf("draw-%x", sha256.Sum256(b)), nil
}

// Draw saves the changed drawing as the next version. The same change on the
// same version returns the version it made, as repeating a post does: an
// agent whose answer was lost sends it again.
func (s *Service) Draw(ctx context.Context, a Actor, id string, in DrawInput) (NoteSaved, error) {
	retry, err := in.retryID(id)
	if err != nil {
		return NoteSaved{}, err
	}
	out, err := s.draw(ctx, a, id, retry, in)
	if kernel.Is(err, kernel.KindConflict) {
		// A change that was saved is stale when it comes again.
		if prev, gerr := s.store.GetPostByRetry(ctx, a.Owner, a.SessionID, retry); gerr == nil {
			return NoteSaved{ArtifactID: prev.ThreadID, PostID: prev.ID, Version: prev.Seq}, nil
		}
	}
	return out, err
}

// draw checks the grant before opening the scene and again with the artifact
// locked when posting. File storage and shape edits run outside the lock.
func (s *Service) draw(ctx context.Context, a Actor, id, retry string, in DrawInput) (NoteSaved, error) {
	var out NoteSaved
	prev, title, err := s.editableDrawing(ctx, a, id, in)
	if err != nil {
		return out, err
	}
	at := attachedFiles(*prev)
	if len(at) == 0 || !sceneFile(at[len(at)-1]) {
		return out, kernel.Invalid("expected a drawing")
	}
	f := at[len(at)-1]
	b, err := s.files.ReadConfirmed(ctx, f, drawing.MaxScene)
	if err != nil {
		return out, err
	}
	scene, err := drawing.Read(b)
	if err != nil {
		return out, err
	}
	b, err = scene.Apply(in.Add, in.Set, in.Remove)
	if err != nil {
		return out, err
	}
	var inside []media.DrawingImage
	var hashesIn []string
	if f.Drawing != nil {
		inside = f.Drawing.Inside
		for _, im := range inside {
			hashesIn = append(hashesIn, im.SHA256)
		}
	}
	if err = scene.Check(hashesIn); err != nil {
		return out, err
	}
	if err = scene.CheckSavable(len(b)); err != nil {
		return out, err
	}
	f.SHA256, f.Size, f.Drawing = fmt.Sprintf("%x", sha256.Sum256(b)), int64(len(b)), nil
	if len(inside) > 0 {
		f.Drawing = &media.DrawingPictures{Inside: inside, Shapes: scene.Count()}
	}
	refs := withPreviews([]media.FileRef{f})
	post := &Post{ID: kernel.NewID("p"), Owner: a.Owner, SessionID: a.SessionID, ByAgent: a.Agent, ByMachine: a.MachineName, RetryID: retry, BaseSeq: in.BaseVersion, Title: title, Files: hashes(refs), Attachments: []Attachment{{File: &f}}, CreatedAt: s.clock.Now()}
	text, html := prev.besideDrawing()
	post.saysOfDrawing(text, html, scene.Words())
	err = s.files.WriteGenerated(ctx, a.Owner, f, b, func(record files.RecordFiles) error {
		return s.checked(ctx, a, func(g *gate) error {
			return s.tx(ctx, func(r Repo, rec *recorder) error {
				to, err := s.postThread(ctx, r, a, target{id: id, gate: g})
				if err != nil {
					return err
				}
				if v := to.t.Version(); v != in.BaseVersion {
					return drawnOver(id, in.BaseVersion, v)
				}
				if err = record(ctx, r); err != nil {
					return err
				}
				result, err := s.postTo(ctx, r, rec, a, to, postPlan{in: ShowInput{Title: title, ThreadID: id, RetryID: retry, BaseVersion: in.BaseVersion}, post: post, files: refs})
				out = NoteSaved{ArtifactID: id, PostID: result.PostID, Version: result.Version}
				return err
			})
		})
	})
	return out, err
}

// drawnOver refuses a change of version base of a drawing that is at latest.
func drawnOver(id string, base, latest int) error {
	return kernel.Conflict("the drawing is at version %d, not %d, so nothing was saved", latest, base).
		WithReason(kernel.ReasonStale).WithArtifact(id).
		WithFix("run `cadenza open %s` to see its shapes now, then draw on version %d", id, latest)
}

func (s *Service) editableDrawing(ctx context.Context, a Actor, id string, in DrawInput) (*Post, string, error) {
	var prev *Post
	var title string
	found := false
	err := s.checked(ctx, a, func(g *gate) error {
		return s.tx(ctx, func(r Repo, _ *recorder) error {
			to, err := s.place(ctx, r, a, target{id: id, gate: g})
			if err != nil {
				return err
			}
			found = true
			if to.t.Kind != librarydomain.KindDrawing {
				return kernel.NotFound("drawing not found")
			}
			if v := to.t.Version(); v != in.BaseVersion {
				return drawnOver(id, in.BaseVersion, v)
			}
			title = to.t.Title
			prev, err = latestPost(ctx, r, to.t)
			return err
		})
	})
	if !found && kernel.Is(err, kernel.KindNotFound) {
		// The same words for every id, so drawing never tells whether it
		// exists. Asking to edit gives the reason to whoever may know it.
		err = kernel.NotFound("artifact %s not found", id).
			WithFix("run `cadenza open %s --edit --reason \"…\"` to ask, or to read why you can't change it", id)
	}
	if err != nil {
		return nil, "", err
	}
	return prev, title, nil
}
