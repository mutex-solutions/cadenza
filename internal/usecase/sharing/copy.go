package sharing

import (
	"bytes"
	"cmp"
	"encoding/json"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/artifactlang"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// Copy is a frozen version held on this server: a public copy another
// server (or this one) published, or a copy sent to a person here. Its
// original is elsewhere and never changes or deletes it.
type Copy struct {
	ID           string
	Owner        kernel.OwnerID // the account that sent or published it here
	Slug         string         // the unguessable part of /p/<slug> and /s/<slug>
	Audience     string
	Content      CopyContent
	StoredDigest [32]byte `json:"-"` // SHA-256 of Content as read by GetCopyBySlug
	Origin       CopyOrigin
	// Page is the end and the switch of a public copy.
	Page sharingdomain.Page
	// Door is the link of a copy for whoever accepts it (AudienceLink), with
	// Page as the end and the switch of that link.
	Door Door
	// KeyID is the host key that made it, which alone may change it.
	KeyID     string
	CreatedAt time.Time
	UpdatedAt time.Time
	RemovedAt *time.Time
}

// NewCopy freezes content for an audience.
func NewCopy(owner kernel.OwnerID, audience string, c CopyContent, o CopyOrigin, now time.Time) (*Copy, error) {
	if audience != sharingdomain.AudiencePublic && audience != sharingdomain.AudiencePerson && audience != sharingdomain.AudienceLink {
		return nil, kernel.Invalid("a copy is %q, %q or %q, not %q", sharingdomain.AudiencePublic, sharingdomain.AudiencePerson,
			sharingdomain.AudienceLink, audience)
	}
	if err := c.prepare(); err != nil {
		return nil, err
	}
	return &Copy{ID: kernel.NewID("c"), Owner: owner, Slug: newSlug(), Audience: audience, Content: c, Origin: o,
		CreatedAt: now, UpdatedAt: now}, nil
}

// newSlug is 128 random bits, the unguessable part of a copy's link.
func newSlug() string { return strings.TrimPrefix(kernel.NewID("x"), "x_") }

// path is the copy's page on this server.
func (c *Copy) path() string { return copyPath(c.Audience, c.Slug) }

func copyPath(audience, slug string) string {
	if audience == sharingdomain.AudiencePublic {
		return "/p/" + slug
	}
	return "/s/" + slug
}

func (c *CopyContent) prepare() error {
	if err := artifactlang.Check(c.Post.Lang); err != nil {
		return err
	}
	c.Title = textform.Compose(c.Title)
	if err := kernel.CheckTitle("title", c.Title, library.MaxTitle); err != nil {
		return err
	}
	c.Title = kernel.CleanTitle(c.Title)
	c.Post.Title = textform.Title(c.Post.Title)
	if c.Version < 1 {
		return kernel.Invalid("a copy holds a published version (1 or more), not %d", c.Version)
	}
	return nil
}

// Replace moves the copy to a newer version of its original (Update copy).
// UpdatedAt is since when the copy holds what it shows, which a report about
// it says, so replacing it with the same content doesn't move it.
func (c *Copy) Replace(content CopyContent, origin CopyOrigin, now time.Time) error {
	if c.Removed() {
		return kernel.NotFound("copy %s was removed", c.ID).WithFix("publish a new copy")
	}
	if err := content.prepare(); err != nil {
		return err
	}
	same, err := sameContent(c.Content, content)
	if err != nil {
		return err
	}
	if !same {
		c.UpdatedAt = now
	}
	origin.ByHandle = c.Origin.ByHandle
	c.Content, c.Origin = content, origin
	return nil
}

// sameContent compares everything a copy holds, as it is stored: a version
// number alone is only what the source says. The HTML is left out: it is made
// here from the rest, and another way of making it is no change of theirs.
func sameContent(a, b CopyContent) (bool, error) {
	a.Post.SummaryHTML, b.Post.SummaryHTML = "", ""
	x, err := json.Marshal(a)
	if err != nil {
		return false, err
	}
	y, err := json.Marshal(b)
	return bytes.Equal(x, y), err
}

// Remove ends the copy: its link stops working.
func (c *Copy) Remove(now time.Time) {
	if c.RemovedAt == nil {
		c.RemovedAt = &now
	}
}

// Removed reports whether the copy was removed or taken back.
func (c *Copy) Removed() bool { return c.RemovedAt != nil }

func contentOf(snap library.Snapshot) CopyContent {
	return CopyContent{Title: snap.Title, Kind: snap.Kind, Version: snap.Version, Summary: snap.Summary, Post: snap.Post}
}

// HasFile reports whether the copy holds the file: attached, as an
// attachment's preview, or shown by a filled template. A hash
// in a chart's row opens nothing.
func (c *Copy) HasFile(sha256 string) bool {
	_, ok := c.fileName(sha256)
	return ok
}

// fileName is what the copy calls one of its files. A preview has no name of
// its own, so it goes by its hash, as a file without one does.
func (c *Copy) fileName(sha256 string) (name string, ok bool) {
	for _, f := range copyFiles(c.Content) {
		if f.SHA256 == sha256 {
			return cmp.Or(f.Name, sha256), true
		}
		ok = ok || f.PreviewSHA256 == sha256
	}
	return sha256, ok
}
