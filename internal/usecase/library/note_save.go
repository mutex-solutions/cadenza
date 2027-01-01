package library

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// NoteSave is a note's text as somebody who may edit it wrote it.
type NoteSave struct {
	// SaveID identifies an invited writer’s save, visible only to that writer.
	SaveID string
	// BaseVersion is the version the text was made from (NoteText.Version).
	BaseVersion int
	Body        string
	Files       []media.FileRef
	// WrittenOn is the version these words were begun on, when lines in them
	// took the place of lines of a newer one. The version keeps it as the one it
	// was made from, so that who wrote those lines can be told. 0 otherwise.
	WrittenOn int
}

// begunOn is the version a post made as version seq says it was made from:
// only one that others followed tells anything.
func begunOn(writtenOn, seq int) int {
	if writtenOn < 1 || writtenOn >= seq-1 {
		return 0
	}
	return writtenOn
}

// NoteSaved is the version that holds the text of a save.
type NoteSaved struct {
	ArtifactID, PostID string
	Version            int
}

func (in NoteSave) check() error {
	if in.SaveID != "" && !sendIDForm.MatchString(in.SaveID) {
		return kernel.Invalid("save_id must be 8 to 64 letters, digits, underscores or hyphens")
	}
	if in.BaseVersion < 1 {
		return kernel.Invalid("saving a note needs the version the text was made from").WithFix("send base_version, from 1")
	}
	return DraftContent{Body: in.Body, Files: in.Files}.check()
}

// isNote reports whether t is a note: a canvas its owner made.
func (t *Thread) isNote() bool { return t.OwnerMade() && t.Kind == librarydomain.KindCanvas }

// SaveNote adds a version with this text to a note, for who may edit it. It is
// theirs, and changes only the text and pictures: the note keeps its name and
// stays archived or taken back from agents. The save is refused, and stores
// nothing, when the note has another version by now or its owner is writing in
// it. A save of just what the latest version holds answers with that version,
// so repeating one whose answer was lost is safe.
func (s *Service) SaveNote(ctx context.Context, x Reach, in NoteSave) (NoteSaved, error) {
	if x.Agent() {
		return NoteSaved{}, kernel.NotFound("artifact not found")
	}
	return s.saveNote(ctx, x, in)
}

func (s *Service) saveNote(ctx context.Context, x Reach, in NoteSave) (NoteSaved, error) {
	t, err := s.store.GetThread(ctx, x.owner, x.id)
	if err != nil {
		return NoteSaved{}, err
	}
	if !t.isNote() {
		return NoteSaved{}, kernel.NotFound("this artifact is not a note")
	}
	if err := in.check(); err != nil {
		return NoteSaved{}, err
	}
	if err := s.staleBefore(ctx, x, t, &in); err != nil {
		return NoteSaved{}, err
	}
	html, fresh, added, err := s.readySave(ctx, x, &in)
	if err != nil {
		return NoteSaved{}, err
	}
	var out NoteSaved
	prepare := func() error { return s.checkNoteDrawings(ctx, fresh) }
	write := func(r Repo, rec *recorder, record files.RecordFiles) error {
		w, err := s.holdSave(ctx, r, x, t)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		same, err := maySave(ctx, r, w, in, now)
		if err != nil {
			return err
		}
		if same != nil {
			out = NoteSaved{ArtifactID: x.id, PostID: same.ID, Version: same.Seq}
			return nil
		}
		if err := record(ctx, r); err != nil {
			return err
		}
		if err := s.countVersion(ctx, r, x, in.Body, now); err != nil {
			return err
		}
		post := &Post{ID: kernel.NewID("p"), Title: w.t.Title, Author: x.author(), AuthorAgent: w.authorAgent, Summary: in.Body, SummaryHTML: html,
			BaseSeq: begunOn(in.WrittenOn, w.t.Version()+1), CreatedAt: now, Attachments: version{files: in.Files}.attachments()}
		// Keep the retry key unique even if two writers pick the same receipt.
		if in.SaveID != "" && !x.Owned() {
			post.RetryID = "note:" + post.ID + ":" + in.SaveID
		}
		if err := s.addSaved(ctx, r, rec, w, post, in.Files); err != nil {
			return err
		}
		out = NoteSaved{ArtifactID: x.id, PostID: post.ID, Version: post.Seq}
		return w.wrote(ctx, r, now)
	}
	err = s.onceOwnerRests(ctx, x, func() error { return s.txAfterFiles(ctx, x, added, prepare, write) })
	return out, err
}

// noteSaveID returns only this reader's receipt, never another kind of retry key.
func (p *Post) noteSaveID(reader kernel.OwnerID) string {
	if reader != "" && reader == p.Author {
		if id, ok := strings.CutPrefix(p.RetryID, "note:"+p.ID+":"); ok {
			return id
		}
	}
	return ""
}

// staleBefore refuses a save that maySave would refuse for its version, before
// its files are read and its text is drawn: versions only go up. A save whose
// words and files are the latest version's goes on, as its answer may have been
// lost: with the files as that version has them, so no older one is read.
func (s *Service) staleBefore(ctx context.Context, x Reach, t *Thread, in *NoteSave) error {
	if in.BaseVersion == t.Version() {
		return nil
	}
	latest, err := latestPost(ctx, s.store, t)
	if err != nil || latest == nil {
		return err
	}
	has := attachedFiles(*latest)
	same := func(a, b media.FileRef) bool { return a.SHA256 == b.SHA256 && a.Name == b.Name }
	if latest.Summary == in.Body && slices.EqualFunc(has, in.Files, same) {
		in.Files = has
		return nil
	}
	return staleNote(ctx, s.store, held{t: t, by: x}, latest)
}

// readySave does what a save needs no locks for: it settles in's files, and
// returns the text as HTML, the files no version of the note has attached, and
// what the note must store for them (noteFiles).
func (s *Service) readySave(ctx context.Context, x Reach, in *NoteSave) (html string, fresh, added []media.FileRef, err error) {
	posts, err := s.versionsWith(ctx, x, in.Files)
	if err != nil {
		return "", nil, nil, err
	}
	if in.Files, fresh, added, err = noteFiles(x, posts, in.Files); err != nil {
		return "", nil, nil, err
	}
	if err := s.checkBlockEchoes(ctx, s.store, x.owner, added); err != nil {
		return "", nil, nil, err
	}
	old := slices.DeleteFunc(withPreviews(in.Files), func(f media.FileRef) bool { return slices.Contains(added, f) })
	if err := s.files.Confirm(ctx, x.owner, old); err != nil {
		return "", nil, nil, err
	}
	return NoteHTML(s.render, in.Body, in.Files), fresh, added, nil
}

// versionsWith are the versions needed to tell what the note has of refs: every
// save would else read the whole history. The latest is enough when it has them
// all just so, as nearly always.
func (s *Service) versionsWith(ctx context.Context, x Reach, refs []media.FileRef) ([]Post, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	latest, err := s.store.LatestPost(ctx, x.owner, x.id)
	if err != nil {
		return nil, err
	}
	has := attachedFiles(*latest)
	if !slices.ContainsFunc(refs, func(f media.FileRef) bool {
		return !slices.ContainsFunc(has, func(old media.FileRef) bool { return equalFile(old, f) })
	}) {
		return []Post{*latest}, nil
	}
	return s.store.ListPosts(ctx, x.owner, x.id)
}

// maySave refuses a save that would cover words its author has not seen. It
// returns the latest version when that holds just what is saved.
func maySave(ctx context.Context, r Repo, w held, in NoteSave, now time.Time) (same *Post, err error) {
	latest, err := latestPost(ctx, r, w.t)
	if err != nil {
		return nil, err
	}
	sameFiles := slices.EqualFunc(attachedFiles(*latest), in.Files, equalFile)
	if latest.Summary == in.Body && sameFiles {
		return latest, nil
	}
	// Only a person may change pictures, including while an agent's save waits.
	if in.BaseVersion != w.t.Version() || w.by.Agent() && !sameFiles {
		return nil, staleNote(ctx, r, w, latest)
	}
	return nil, ownerAtRest(ctx, r, w, now)
}

// addSaved stores post as the note's next version, under the name the note has.
func (s *Service) addSaved(ctx context.Context, r Repo, rec *recorder, w held, post *Post, refs []media.FileRef) error {
	var err error
	if post.Seq, err = w.t.KeepVersion(w.t.Title, post.CreatedAt); err != nil {
		return err
	}
	if err := r.UpdateThread(ctx, w.t); err != nil {
		return err
	}
	if err := rec.addOwnerPost(ctx, w.t, post, withPreviews(refs), w.by.actor()); err != nil {
		return err
	}
	return s.followVersion(ctx, r, rec, w.t, post, false)
}

// noteFiles are the files of a save as it stores them, which of them no
// version has attached, and which files, with previews, the note does not have
// yet. A file one of its versions has
// stays what it is there, with the pictures inside it, under the name the save
// gives it: an invited person adds pictures and nothing else, also not by
// calling a picture a page later. What is new must be the caller's own upload,
// so nobody gets at a file of the owner's by naming it.
func noteFiles(x Reach, posts []Post, in []media.FileRef) (refs, fresh, added []media.FileRef, err error) {
	var known []media.FileRef // newest version first
	stored := map[string]bool{}
	for i := range slices.Backward(posts) {
		for _, f := range attachedFiles(posts[i]) {
			known = append(known, f)
			stored[f.SHA256], stored[f.PreviewSHA256] = true, true
		}
	}
	refs = slices.Clone(in)
	for i, f := range refs {
		if was, ok := sameFile(known, f); ok {
			was.Name = f.Name
			refs[i] = was
			continue
		}
		if !x.Owned() && media.KindOf(f.Type) != media.KindImage && !sceneFile(f) {
			return nil, nil, nil, kernel.Invalid("only pictures can be added to someone else's note, and %q is none", f.Name).
				WithFix("attach it to a comment instead")
		}
		fresh = append(fresh, f)
	}
	added = slices.DeleteFunc(withPreviews(fresh), func(f media.FileRef) bool { return stored[f.SHA256] })
	return refs, fresh, added, nil
}

// sameFile is f as the note has it: just so, else under its name, else under
// any. A picture can be there twice, and a save sent again has to find what the
// first one stored.
func sameFile(known []media.FileRef, f media.FileRef) (media.FileRef, bool) {
	var found media.FileRef
	for _, was := range known {
		switch {
		case equalFile(was, f):
			return was, true
		case was.SHA256 != f.SHA256:
		case found.SHA256 == "", was.Name == f.Name && found.Name != f.Name:
			found = was
		}
	}
	return found, found.SHA256 != ""
}

// staleNote refuses a save whose text was not made from the latest version,
// and says who made that one.
func staleNote(ctx context.Context, r Repo, w held, latest *Post) error {
	who := latest.Author
	if who == "" {
		who = w.t.Owner
	}
	var name string
	switch {
	case w.by.Agent():
		name = "someone else"
	case latest.AuthorAgent != "":
		p, err := r.PersonName(ctx, w.by.caller, who)
		if err != nil {
			return err
		}
		name = MemberAgentLabel(latest.AuthorAgent, p.Handle)
	case latest.Author == "" && latest.ByAgent != "":
		name = "an agent"
	case who == w.by.caller:
		name = "you"
	default:
		p, err := r.PersonName(ctx, w.by.caller, who)
		if err != nil {
			return err
		}
		name = p.shown()
	}
	return kernel.Conflict("%s changed the note meanwhile", name).WithReason(kernel.ReasonStale).
		WithFix("read the note again, bring your changes into it, then save with its version").WithArtifact(w.t.ID)
}

// ownerRests is the refusal of a change over text its owner stopped writing.
type ownerRests struct{ error }

func (e *ownerRests) Unwrap() error { return e.error }

// onceOwnerRests makes an invited person's change of a note. When all that
// refuses it is text the owner saved a while ago, that text is kept as a version
// now and not after KeepAfter, and the change is tried against it: made from
// the version before, it is refused as any stale one, so that its writer reads
// the owner's text and brings both together. The server merges nothing.
func (s *Service) onceOwnerRests(ctx context.Context, x Reach, change func() error) error {
	err := change()
	var rests *ownerRests
	if !errors.As(err, &rests) {
		return err
	}
	if err := s.KeepNote(ctx, x.owner, x.id); kernel.Is(err, kernel.KindConflict) {
		return rests.error // they write again
	} else if err != nil {
		return err
	}
	return change()
}

// ownerAtRest refuses a version while the owner's draft holds text that is no
// version yet: what they are writing is theirs to publish, and a version made
// without it would be news they have not seen.
func ownerAtRest(ctx context.Context, r Repo, w held, now time.Time) error {
	d, err := dirtyDraft(ctx, r, w.t.Owner, w.t.ID)
	if d == nil || err != nil {
		return err
	}
	if w.by.Owned() {
		return kernel.Conflict("you are writing in this note in another window").WithReason(kernel.ReasonWriting).
			WithFix("go on there, or try again in a few minutes").WithArtifact(w.t.ID)
	}
	refuse := func(e *kernel.Error) error {
		e = e.WithReason(kernel.ReasonWriting).WithFix("try again in a few minutes").WithArtifact(w.t.ID)
		if now.Sub(d.UpdatedAt) < writingFor {
			return e
		}
		return &ownerRests{e}
	}
	if w.by.Agent() {
		return refuse(kernel.Conflict("the owner is writing in this note now"))
	}
	name, err := r.PersonName(ctx, w.by.caller, w.t.Owner)
	if err != nil {
		return err
	}
	return refuse(kernel.Conflict("%s is writing in this note now", name.shown()))
}
