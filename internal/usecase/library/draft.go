package library

import (
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Draft is a canvas the owner is writing: saved as they type,
// private to them, never read by an agent call and never copied. Publishing
// turns it into the canvas's next version and removes it.
type Draft struct {
	ID    string
	Owner kernel.OwnerID
	// ArtifactID is the published canvas the draft changes; "" for a canvas
	// not published yet.
	ArtifactID string
	// ClientID is the phone or browser the draft was started on ("" when it
	// isn't known); ClientName its name, which only ListDrafts reads.
	ClientID   string
	ClientName string
	Title      string
	Body       string // Markdown; attached files are written ![name](file:<sha256>)
	Files      []media.FileRef
	CreatedAt  time.Time
	UpdatedAt  time.Time
	// Revision advances on every save; publish compares it to detect a save
	// that landed in the same millisecond as its own read.
	Revision int64
}

// NewDraft starts a draft, of a new canvas or of the canvas artifactID.
func NewDraft(owner kernel.OwnerID, artifactID string, c DraftContent, now time.Time) (*Draft, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	return &Draft{ID: kernel.NewID("d"), Owner: owner, ArtifactID: artifactID, Title: c.Title, Body: c.Body, Files: c.Files,
		CreatedAt: now, UpdatedAt: now, Revision: 1}, nil
}

// DraftContent is what the owner wrote.
type DraftContent struct {
	Title string
	Body  string
	Files []media.FileRef
}

// check validates what a draft may hold. A draft may be empty: it saves
// while the owner types; publishing asks for more (publishable).
func (c DraftContent) check() error {
	if err := checkText("title", c.Title, false, MaxTitle); err != nil {
		return err
	}
	if err := checkText("body", c.Body, false, MaxCanvasBody); err != nil {
		return err
	}
	return checkFiles(c.Files)
}

// Update replaces the draft's content.
func (d *Draft) Update(c DraftContent, now time.Time) error {
	if err := c.check(); err != nil {
		return err
	}
	d.Title, d.Body, d.Files, d.UpdatedAt = c.Title, c.Body, c.Files, now
	return nil
}

// publishable checks that the draft can become a version: a title, and a
// body or files.
func (d *Draft) publishable() error {
	if strings.TrimSpace(d.Title) == "" {
		return kernel.Invalid("the canvas needs a title before it is published").WithFix("give the draft a title")
	}
	if strings.TrimSpace(d.Body) == "" && len(d.Files) == 0 {
		return kernel.Invalid("the canvas is empty").WithFix("write something or attach a file, then publish")
	}
	return nil
}

// Wire is the draft as the API shows it.
func (d *Draft) Wire() DraftView {
	files := d.Files
	if files == nil {
		files = []media.FileRef{}
	}
	return DraftView{ID: d.ID, ArtifactID: d.ArtifactID, Title: d.Title, Body: d.Body, Files: files,
		CreatedAt: kernel.Millis(d.CreatedAt), UpdatedAt: kernel.Millis(d.UpdatedAt)}
}

// checkFiles checks the files of an upload or a canvas: at most
// MaxAttachments, each one well formed, none a secrets file by its name.
func checkFiles(files []media.FileRef) error {
	if len(files) > MaxAttachments {
		return kernel.Invalid("at most %d files per artifact, got %d", MaxAttachments, len(files))
	}
	for _, f := range files {
		if err := f.Validate(); err != nil {
			return err
		}
		if media.SecretFileName(f.Name) {
			return kernel.Invalid("%s looks like a secrets file; Cadenza does not store it", f.Name).
				WithFix("leave it out, or upload a copy with the secrets removed")
		}
	}
	return nil
}
