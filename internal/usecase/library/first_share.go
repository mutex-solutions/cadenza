package library

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"math"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// What the owner is told before the first share of an artifact: how much the
// person will see, and whether a version, also an old one, holds what looks
// like a password or a key.

// FirstShare is how much of an artifact somebody sees who is let in.
type FirstShare struct {
	// Versions are counted as the apps' tabs do: without the posts that are
	// only a question.
	Versions int
	// Files are the different files the versions and replies show, a picture's
	// preview not among them. While Check is CheckUnfinished there may be more.
	Files int
	// Comments are the owner's own, without answers and verdicts.
	Comments int
	// Pages are those of the latest version, 0 without pages.
	Pages int
	Check SecretCheck
}

// What a SecretCheck says.
const (
	CheckClean      = "clean"
	CheckFound      = "found"
	CheckUnfinished = "unfinished"
)

// Where in a version a secret is.
const (
	SecretInText  = "text"
	SecretInFile  = "file"
	SecretInDraft = "draft" // what the owner wrote in a note since its newest version
)

// SecretCheck is what looking for secrets came to, from the newest version to
// the oldest. It stops at the first one it finds, and never holds what it found.
type SecretCheck struct {
	State string
	// Version is the one it stopped at, found or unfinished; 0 for the draft.
	Version int
	// Number is Version as the apps' tabs count it; 0 for the draft, and for a
	// post that is only a question.
	Number int
	// Kind is the rule that matched (media.ScanText), or secretFileKind.
	Kind  string
	Where string
}

// secretFileKind is a file whose name says it holds secrets.
const secretFileKind = "secret-file"

const (
	// firstShareTime is how long the look at the versions takes at most: the
	// owner waits for it with the sheet open.
	firstShareTime = 3 * time.Second
	// scanWindow is how much of a file is in memory at once. A secret across
	// two windows is found by scanOverlap, which the second one starts with.
	scanWindow  = 256 << 10
	scanOverlap = 2 << 10
)

// Versions reads the parts of an artifact needed before sharing it.
type Versions interface {
	// PostsBefore returns a bounded page below seq, newest first, with title,
	// summary, question flag and attachments. An empty page ends the scan.
	PostsBefore(ctx context.Context, owner kernel.OwnerID, threadID string, seq int) ([]Post, error)
	// CountVersions counts the posts numbered up to seq that are not only a
	// question: the number the apps' tabs give seq when it is a version.
	CountVersions(ctx context.Context, owner kernel.OwnerID, threadID string, seq int) (int, error)
	// ReplyBriefs is the kind and files of every reply, without its text.
	ReplyBriefs(ctx context.Context, owner kernel.OwnerID, threadID string) ([]ReplyBrief, error)
}

// ReplyBrief is a reply's kind and files.
type ReplyBrief struct {
	Kind  string
	Files []media.FileRef
}

// FirstShare is what the owner is told before the first share of artifact id.
// For anybody else, invited people too, the artifact is not found.
func (s *Service) FirstShare(ctx context.Context, c Caller, id string) (FirstShare, error) {
	x, err := s.Resolve(ctx, c, id, librarydomain.RoleOwner)
	if err != nil {
		return FirstShare{}, err
	}
	out := FirstShare{}
	if out.Versions, err = s.store.CountVersions(ctx, x.owner, id, math.MaxInt32); err != nil {
		return FirstShare{}, err
	}
	replies, err := s.store.ReplyBriefs(ctx, x.owner, id)
	if err != nil {
		return FirstShare{}, err
	}
	inTime, cancel := context.WithTimeout(ctx, firstShareTime)
	defer cancel()
	look := newSecretLook(func(ctx context.Context, sha256 string) (io.ReadCloser, error) {
		return s.files.Open(ctx, x.owner, sha256)
	})
	err = s.lookThrough(inTime, x, look, &out)
	if err != nil && inTime.Err() == nil {
		return FirstShare{}, err // a failure, not the end of the time
	}
	if err != nil {
		look.unfinished()
	}
	for _, r := range replies {
		switch r.Kind {
		case librarydomain.ReplyNote, librarydomain.ReplyComment, librarydomain.ReplySketch:
			out.Comments++
		}
		for _, f := range r.Files {
			look.files[f.SHA256] = true
		}
	}
	out.Files, out.Check = len(look.files), look.result()
	if out.Check.Version > 0 && !look.question {
		out.Check.Number, err = s.store.CountVersions(ctx, x.owner, id, out.Check.Version)
	}
	return out, err
}

// lookThrough takes the draft and then every version, the newest first, one
// bounded page at a time. It goes on to the oldest after a find, for the files.
func (s *Service) lookThrough(ctx context.Context, x Reach, look *secretLook, out *FirstShare) error {
	d, err := s.store.ArtifactDraft(ctx, x.owner, x.id)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	if err == nil && d.Dirty() {
		if err := look.draft(ctx, d); err != nil {
			return err
		}
	}
	latest := true
	for before := math.MaxInt32; ; {
		posts, err := s.store.PostsBefore(ctx, x.owner, x.id, before)
		if err != nil || len(posts) == 0 {
			return err
		}
		for i := range posts {
			p := &posts[i]
			if latest && !p.Question {
				out.Pages, latest = pageCount(p.Attachments), false
			}
			before = p.Seq
			if err := look.post(ctx, p); err != nil {
				return err
			}
		}
	}
}

// secretLook looks for the first secret, version after version.
type secretLook struct {
	open func(ctx context.Context, sha256 string) (io.ReadCloser, error)
	// files are those the versions show; each is read once.
	files map[string]bool
	at    SecretCheck
	// question: the post it is at, or stopped at, is only a question.
	question bool
}

func newSecretLook(open func(context.Context, string) (io.ReadCloser, error)) *secretLook {
	return &secretLook{open: open, files: map[string]bool{}}
}

// result is what it came to once nothing is left.
func (l *secretLook) result() SecretCheck {
	if l.at.State == "" {
		return SecretCheck{State: CheckClean}
	}
	return l.at
}

// unfinished stops the look where it is, unless it had stopped before.
func (l *secretLook) unfinished() {
	if l.at.State == "" {
		l.at.State = CheckUnfinished
	}
}

// found stops the look when kind names a rule.
func (l *secretLook) found(kind, where string) bool {
	if kind != "" {
		l.at.State, l.at.Kind, l.at.Where = CheckFound, kind, where
	}
	return kind != ""
}

func (l *secretLook) draft(ctx context.Context, d *Draft) error {
	if l.found(cmp.Or(media.FirstSecret(d.Title), media.FirstSecret(d.Body)), SecretInDraft) {
		return nil
	}
	return l.inFiles(ctx, d.Files, SecretInDraft)
}

func (l *secretLook) post(ctx context.Context, p *Post) error {
	refs := postFiles(*p)
	if l.at.State == "" {
		l.at.Version, l.question = p.Seq, p.Question
		if err := l.inPost(ctx, p, refs); err != nil {
			return err
		}
	}
	for _, f := range refs {
		l.files[f.SHA256] = true
	}
	return ctx.Err()
}

func (l *secretLook) inPost(ctx context.Context, p *Post, refs []media.FileRef) error {
	if l.found(cmp.Or(media.FirstSecret(p.Title), media.FirstSecret(p.Summary)), SecretInText) {
		return nil
	}
	for _, a := range p.Attachments {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if a.File == nil && l.found(media.FirstSecretInJSON(a.Data), SecretInText) {
			return nil
		}
	}
	return l.inFiles(ctx, refs, SecretInFile)
}

// inFiles looks at the files no newer version had.
func (l *secretLook) inFiles(ctx context.Context, refs []media.FileRef, where string) error {
	for _, f := range refs {
		if media.SecretFileName(f.Name) {
			l.found(secretFileKind, where)
			return nil
		}
		if l.found(media.FirstSecret(f.Name), where) {
			return nil
		}
		if l.files[f.SHA256] || f.Type != media.TypeHTML && f.Type != media.TypeOctetStream {
			continue // a picture, a video or a PDF is not text
		}
		kind, err := l.inFile(ctx, f.SHA256)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case kernel.Is(err, kernel.KindNotFound):
			continue // no bytes to show anybody
		case err != nil:
			l.unfinished()
			return nil //nolint:nilerr // storage doesn't answer: the numbers still stand
		case l.found(kind, where):
			return nil
		}
	}
	return nil
}

// inFile is the rule a text file breaks, "" for none and for one that is not
// text.
func (l *secretLook) inFile(ctx context.Context, sha256 string) (string, error) {
	rc, err := l.open(ctx, sha256)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	buf := make([]byte, scanWindow)
	var wide media.Wide // of a file saved with two or four bytes a character
	plain := false
	for kept, first := 0, true; ; first = false {
		n, err := io.ReadFull(rc, buf[kept:])
		part := buf[:kept+n]
		if first {
			wide = media.WideText(part)
			plain = !wide.Sure() && bytes.IndexByte(part, 0) < 0
			if !plain && !wide.Possible() {
				return "", nil
			}
		}
		texts := wide.Texts(part) // the windows and what is kept are whole characters
		if plain {
			texts = append(texts, part)
		}
		for _, text := range texts {
			if kind := media.FirstSecret(string(text)); kind != "" {
				return kind, nil
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return "", nil
		}
		if err != nil {
			return "", kernel.Unavailable("file storage is not reachable")
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		kept = copy(buf, part[len(part)-scanOverlap:])
	}
}
