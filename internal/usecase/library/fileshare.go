package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Exported is one artifact's latest version, as a .cadenza file holds it
// (ADR-0021): its text, its files and its filled templates' data.
type Exported struct {
	ID, Title, Kind string
	Version         int
	Body            string
	Files           []media.FileRef
	Blocks          []ExportedBlock
}

// ExportedBlock is one filled template: its name and the data it was sent.
type ExportedBlock struct {
	Template string
	Data     []byte
}

// Export reads the latest version of an artifact the owner has, theirs or
// an agent's, for a .cadenza file.
func (s *Service) Export(ctx context.Context, owner kernel.OwnerID, id string) (Exported, error) {
	t, err := s.store.GetThread(ctx, owner, id)
	if err != nil {
		return Exported{}, err
	}
	posts, err := s.store.ListPosts(ctx, owner, id)
	if err != nil {
		return Exported{}, err
	}
	if len(posts) == 0 {
		return Exported{}, kernel.NotFound("%s has nothing published to export", id)
	}
	p := posts[len(posts)-1]
	out := Exported{ID: t.ID, Title: t.Title, Kind: t.Kind, Version: p.Seq, Body: p.Summary}
	for _, a := range p.Attachments {
		if a.File != nil {
			out.Files = append(out.Files, *a.File)
		} else if a.Template != "" {
			out.Blocks = append(out.Blocks, ExportedBlock{Template: a.Template, Data: a.Data})
		}
	}
	return out, nil
}

// Imported is an artifact opened from a .cadenza file, its files already
// stored.
type Imported struct {
	Title string
	Body  string // Markdown
	Files []media.FileRef
}

// Import adds an artifact opened from a .cadenza file (R78) as the owner's
// read-only upload: its text rendered like a canvas, its files attached.
func (s *Service) Import(ctx context.Context, owner kernel.OwnerID, in Imported) (PublishOutput, error) {
	if err := checkFiles(in.Files); err != nil {
		return PublishOutput{}, err
	}
	if err := checkText("text", in.Body, false, MaxCanvasBody); err != nil {
		return PublishOutput{}, err
	}
	if err := s.files.Confirm(ctx, owner, withPreviews(in.Files)); err != nil {
		return PublishOutput{}, err
	}
	now := s.clock.Now()
	t, err := NewOwnerArtifact(owner, librarydomain.KindUpload, in.Title, now)
	if err != nil {
		return PublishOutput{}, err
	}
	v := version{title: in.Title, body: in.Body, html: s.renderCanvas(in.Body, in.Files), files: in.Files, at: now}
	var out PublishOutput
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		out, err = s.publishIn(ctx, r, rec, t, true, v)
		return err
	})
	return out, err
}
