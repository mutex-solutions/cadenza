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
	"github.com/mutex-solutions/cadenza/internal/template"
)

// What the owner is told before the first share of an artifact: how much the
// person will see, and whether what they will see, old versions too, holds what
// looks like a password or a key.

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

// Where a secret is: in a version's text or a file of it, or outside the versions.
const (
	SecretInText     = "text"
	SecretInFile     = "file"
	SecretInDraft    = "draft"    // what the owner wrote in a note since its newest version
	SecretInTitle    = "title"    // the artifact's title now, when no version it saw holds it too
	SecretInReply    = "reply"    // a comment, a verdict or the agent's reply to it, a file with one, or its closing words
	SecretInQuestion = "question" // a question or an answer to it
)

// SecretCheck is what looking for secrets came to: the draft, the title, the
// versions from the newest to the oldest, then replies and questions. It names
// the first one it finds, and never holds what it found.
type SecretCheck struct {
	State string
	// Version is the one it stopped at, found or unfinished; 0 for what is in
	// no version.
	Version int
	// Number is Version as the apps' tabs count it; 0 without one, and for a
	// post that is only a question.
	Number int
	// Kind is the rule that matched (media.ScanText), or secretFileKind.
	Kind  string
	Where string
}

// secretFileKind is a file whose name says it holds secrets.
const secretFileKind = "secret-file"

const (
	// firstShareTime is how long the look takes at most: the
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
	replies, err := s.store.ListReplies(ctx, x.owner, id)
	if err != nil {
		return FirstShare{}, err
	}
	questions, err := s.store.ListQuestions(ctx, x.owner, id)
	if err != nil {
		return FirstShare{}, err
	}
	inTime, cancel := context.WithTimeout(ctx, firstShareTime)
	defer cancel()
	title := ""
	if x.readThread.OwnerMade() {
		title = x.readThread.Title // an agent's is its first version's, and stays
	}
	look := newSecretLook(title, func(ctx context.Context, sha256 string) (io.ReadCloser, error) {
		return s.files.Open(ctx, x.owner, sha256)
	})
	err = look.inSaid(inTime, x.readThread.Summary, replies, questions)
	if err == nil {
		err = s.lookThrough(inTime, x, look, &out)
	}
	if err == nil {
		err = look.inReplyFiles(inTime, replies)
	}
	if err != nil && inTime.Err() == nil {
		return FirstShare{}, err // a failure, not the end of the time
	}
	if err != nil {
		look.unfinished()
		err = nil
	}
	for i := range replies {
		switch replies[i].Kind {
		case librarydomain.ReplyNote, librarydomain.ReplyComment, librarydomain.ReplySketch:
			out.Comments++
		}
		look.saw(replies[i].Files)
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
		if err := look.draft(ctx, d, NoteHTML(s.render, d.Body, d.Files)); err != nil {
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
	// files are those the versions and replies show; each is read once.
	files map[string]bool
	at    SecretCheck
	// question: the post it is at, or stopped at, is only a question.
	question bool
	// title is the artifact's when the owner can change it, and titleKind the
	// rule it breaks.
	title, titleKind string
	// said is what it found in the words of replies and questions.
	said SecretCheck
	// latest: the newest version is looked through and clean.
	latest bool
}

func newSecretLook(title string, open func(context.Context, string) (io.ReadCloser, error)) *secretLook {
	return &secretLook{open: open, files: map[string]bool{}, title: title, titleKind: media.FirstSecret(title)}
}

// result is what it came to once nothing is left. The title comes before the
// versions: the owner can change it. A reply or a question comes after them,
// and is named only when a copy of the latest version, which is without it, is
// known to be clean.
func (l *secretLook) result() SecretCheck {
	switch {
	case l.at.State == CheckFound && l.at.Where == SecretInDraft:
		return l.at
	case l.titleKind != "":
		return SecretCheck{State: CheckFound, Kind: l.titleKind, Where: SecretInTitle}
	case l.at.State == CheckFound:
		return l.at
	case l.said.State != "" && (l.latest || l.at.State == ""):
		return l.said
	case l.at.State == "":
		return SecretCheck{State: CheckClean}
	}
	return l.at
}

// saw keeps the files that were looked at, or only counted.
func (l *secretLook) saw(refs []media.FileRef) {
	for _, f := range refs {
		l.files[f.SHA256] = true
	}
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

func (l *secretLook) draft(ctx context.Context, d *Draft, rendered string) error {
	if l.found(cmp.Or(media.FirstSecret(d.Title), media.FirstSecret(d.Body), secretShown(rendered)), SecretInDraft) {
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
		l.latest = l.latest || l.at.State == "" && !p.Question
	}
	if l.at.State == CheckFound && !l.latest && p.Title == l.title {
		// Another title would not take it out of what they see. With the
		// newest version clean the title is named: a copy of it takes the title.
		l.titleKind = ""
	}
	l.saw(refs)
	return ctx.Err()
}

func (l *secretLook) inPost(ctx context.Context, p *Post, refs []media.FileRef) error {
	inText := SecretInText
	if p.Question {
		inText = SecretInQuestion
	}
	if l.found(cmp.Or(media.FirstSecret(p.Title), media.FirstSecret(p.Summary), secretShown(p.SummaryHTML)), inText) {
		return nil
	}
	for _, a := range p.Attachments {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if a.File == nil && l.found(cmp.Or(media.FirstSecretInJSON(a.Data), secretShown(template.RenderedFields(a.View)...)), inText) {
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
