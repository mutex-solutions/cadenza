package library

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/drawing"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

func singleScene(p *Post) bool {
	return len(p.Attachments) == 1 && p.Attachments[0].File != nil && sceneFile(*p.Attachments[0].File)
}

func (s *Service) agentScene(ctx context.Context, p *Post) error {
	f := p.Attachments[0].File
	b, err := s.files.ReadAgentUpload(ctx, p.Owner, p.SessionID, *f, drawing.MaxScene)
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
	p.Summary, p.SummaryHTML = scene.Words(), ""
	return nil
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

// Draw checks the grant before opening the scene and again with the artifact
// locked when posting. File storage and shape edits run outside the lock.
func (s *Service) Draw(ctx context.Context, a Actor, id string, in DrawInput) (NoteSaved, error) {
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
	retry := kernel.NewID("draw")
	post := &Post{ID: kernel.NewID("p"), Owner: a.Owner, SessionID: a.SessionID, ByAgent: a.Agent, ByMachine: a.MachineName, RetryID: retry, BaseSeq: in.BaseVersion, Title: title, Summary: scene.Words(), Files: hashes(refs), Attachments: []Attachment{{File: &f}}, CreatedAt: s.clock.Now()}
	err = s.files.WriteGenerated(ctx, a.Owner, f, b, func(record files.RecordFiles) error {
		return s.checked(ctx, a, id, func(g *gate) error {
			return s.tx(ctx, func(r Repo, rec *recorder) error {
				to, err := s.place(ctx, r, a, target{id: id, gate: g})
				if err != nil {
					return err
				}
				if to.t.Version() != in.BaseVersion {
					return drawingStale(id)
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

func (s *Service) editableDrawing(ctx context.Context, a Actor, id string, in DrawInput) (*Post, string, error) {
	var prev *Post
	var title string
	found := false
	err := s.checked(ctx, a, id, func(g *gate) error {
		return s.tx(ctx, func(r Repo, _ *recorder) error {
			to, err := s.place(ctx, r, a, target{id: id, gate: g})
			if err != nil {
				return err
			}
			found = true
			if to.t.Kind != librarydomain.KindDrawing {
				return kernel.NotFound("drawing not found")
			}
			if to.t.Version() != in.BaseVersion {
				return drawingStale(id)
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
