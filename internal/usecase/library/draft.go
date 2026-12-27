package library

import (
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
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
	// ClientID and ClientName are the phone or browser the draft was started
	// on and the name it had then; "" when it isn't known.
	ClientID   string
	ClientName string
	Title      string
	Body       string // Markdown; attached images are written ![alt](name) or ![alt](file:<sha256>)
	Files      []media.FileRef
	CreatedAt  time.Time
	UpdatedAt  time.Time
	// Revision advances on every save. A save based on an older one is
	// refused, and publish compares it to detect a save that landed in the
	// same millisecond as its own read.
	Revision int64
	// MentionSeq bounds name assignments at the last body save. A negative
	// value means this revision cannot invite anyone.
	MentionSeq int64
	// BaseVersion is the published version of the canvas the text was made
	// from; 0 when the app that saved it didn't say.
	BaseVersion int
	// Live: the server may keep this draft's text as a version by itself
	// (note.go). Only a save that says so makes a draft live.
	Live bool
	// KeptRevision is the revision last kept; equal to Revision, the draft
	// holds nothing that is no version.
	KeptRevision int64
	// OnlyOwner: the canvas this draft becomes starts hidden and for the
	// owner only.
	OnlyOwner bool
	// unsaid: the app can't say how the canvas starts, so how new notes start
	// decided. Only while it is published.
	unsaid bool
}

// NewDraft starts a draft, of a new canvas or of the canvas artifactID.
func NewDraft(owner kernel.OwnerID, artifactID string, c DraftContent, now time.Time) (*Draft, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	return &Draft{ID: kernel.NewID("d"), Owner: owner, ArtifactID: artifactID, Title: textform.Title(c.Title), Body: c.Body, Files: c.Files,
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
	if err := checkText("title", textform.Compose(c.Title), false, MaxTitle); err != nil {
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
	d.Title, d.Body, d.Files, d.UpdatedAt = textform.Title(c.Title), c.Body, c.Files, now
	d.Revision++
	return nil
}

// holds reports whether the draft already has this content.
func (d *Draft) holds(c DraftContent) bool {
	return d.Title == textform.Title(c.Title) && d.Body == c.Body && slices.EqualFunc(d.Files, c.Files, equalFile)
}

// publishable checks that the draft can become a version: a title, and a
// body or files.
func (d *Draft) publishable() error {
	if strings.TrimSpace(d.Title) == "" {
		return kernel.Invalid("the note needs a title before it is published").WithFix("give the draft a title")
	}
	if strings.TrimSpace(d.Body) == "" && len(d.Files) == 0 {
		return kernel.Invalid("the note is empty").WithFix("write something or attach a file, then publish")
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
		CreatedAt: kernel.Millis(d.CreatedAt), UpdatedAt: kernel.Millis(d.UpdatedAt), Revision: d.Revision,
		BaseVersion: d.BaseVersion, Live: d.Live, Dirty: d.Dirty()}
}

// checkFiles checks the files of an upload or a canvas: at most
// MaxAttachments, each one well formed, none a secrets file by its name.
func checkFiles(files []media.FileRef) error {
	if len(files) > MaxAttachments {
		return kernel.Invalid("at most %d files per artifact, got %d", MaxAttachments, len(files))
	}
	return checkFileRefs(files)
}

func checkFileRefs(files []media.FileRef) error {
	for _, f := range files {
		if err := f.Validate(); err != nil {
			return err
		}
		if err := media.RefuseSecretFile(f.Name); err != nil {
			return err
		}
	}
	return nil
}
