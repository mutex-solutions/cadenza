package library

import (
	"context"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Snapshot is one published version of one of the owner's artifacts; a
// version of 0 is the latest.
func (s *Service) Snapshot(ctx context.Context, owner kernel.OwnerID, id string, version int) (Snapshot, error) {
	if version < 0 {
		return Snapshot{}, kernel.Invalid("a version is 0 or more, got %d", version).
			WithFix("pass a published version, or 0 for the latest")
	}
	row, err := s.store.GetThreadRow(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return Snapshot{}, kernel.NotFound("artifact %s not found", id)
	}
	if err != nil {
		return Snapshot{}, err
	}
	return s.snapshot(ctx, row, version)
}

// A reader can keep a canvas between our thread lookup and the draft check.
// Match the title to the versions we actually read, even when the draft was clean.
func (s *Service) postsForRead(ctx context.Context, t *Thread) ([]Post, error) {
	posts, err := s.store.ListPosts(ctx, t.Owner, t.ID)
	if t.Kind == librarydomain.KindDrawing {
		showDrawingWords(posts)
	}
	if err != nil || !t.OwnerMade() || len(posts) == 0 {
		return posts, err
	}
	s.renewNotes(ctx, t, posts)
	last := &posts[len(posts)-1]
	if last.Seq != t.Version() {
		current, err := s.store.GetThread(ctx, t.Owner, t.ID)
		if err != nil {
			return nil, err
		}
		if current.Version() != last.Seq {
			// Another version arrived during the refresh. Use the saved title, not a later one.
			t.Title = last.Title
			return posts, nil
		}
		*t = *current
	}
	if t.isNote() {
		// A rename changes the note, not the title saved in its history.
		last.Title = t.Title
	}
	return posts, nil
}

// CheckRead refuses an agent that may not read the artifact now: hidden or
// missing is "not found", listed but unreadable is refused. It only reads.
func (s *Service) CheckRead(ctx context.Context, a Actor, id string) error {
	_, err := s.readableRow(ctx, a, id)
	return err
}

func (s *Service) readableRow(ctx context.Context, a Actor, id string) (*ThreadRow, error) {
	p, err := s.policy(ctx, a, id)
	if err != nil {
		return nil, err
	}
	row, err := s.store.GetThreadRow(ctx, a.Owner, id)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	var t *Thread
	if row != nil {
		t = &row.Thread
	}
	switch decide(p, t) {
	case permissiondomain.Unseen:
		return nil, permission.NotFound(id)
	case permissiondomain.Ask:
		return nil, permission.NotReadable(id)
	}
	return row, nil
}

// AgentSnapshot is Snapshot for an agent that may read it (CheckRead).
func (s *Service) AgentSnapshot(ctx context.Context, a Actor, id string) (Snapshot, error) {
	row, err := s.readableRow(ctx, a, id)
	if err != nil {
		return Snapshot{}, err
	}
	snap, err := s.snapshot(ctx, row, 0)
	snap.Own = row.owns(a)
	return snap, err
}

// LatestVersion is the artifact's latest published version.
func (s *Service) LatestVersion(ctx context.Context, owner kernel.OwnerID, id string) (int, error) {
	row, err := s.store.GetThreadRow(ctx, owner, id)
	if err != nil {
		return 0, err
	}
	return row.Posts, nil
}

func (s *Service) snapshot(ctx context.Context, row *ThreadRow, version int) (Snapshot, error) {
	if version == 0 && row.OwnerMade() {
		if err := s.KeepNote(ctx, row.Owner, row.ID); err != nil {
			return Snapshot{}, err
		}
	}
	all, err := s.postsForRead(ctx, &row.Thread)
	if err != nil {
		return Snapshot{}, err
	}
	posts, err := s.workPosts(ctx, row.Owner, row.ID, all)
	if err != nil {
		return Snapshot{}, err
	}
	if len(posts) == 0 {
		return Snapshot{}, kernel.Conflict("there's nothing to share yet: this artifact only holds a question").
			WithFix("share it once it has a version")
	}
	latest := posts[len(posts)-1]
	chosen, number := latest, len(posts)
	if version != 0 {
		found := false
		for i, p := range posts {
			if p.Seq == version {
				chosen, number, found = p, i+1, true
				break
			}
		}
		if !found {
			return Snapshot{}, kernel.Invalid("artifact %s has no version %d", row.ID, version).
				WithFix("pick a published version from 1 to %d", latest.Seq)
		}
	}
	chosen = withDrawingPictures(chosen, all)
	title := versionTitle(row.Title, chosen, posts)
	snap := Snapshot{Title: title, Kind: row.Kind, Version: chosen.Seq, Number: number,
		Summary: chosen.Summary, Lines: chosen.lines, Post: postView(chosen), Files: postFiles(chosen)}
	if snap.Kind == librarydomain.KindUpload && openedDrawing(chosen) {
		snap.Kind = librarydomain.KindDrawing
	}
	return snap, nil
}

// withDrawingPictures is a note's version with the picture of each drawing in
// its text: one it no longer has comes from the newest version before it that
// has it, never from a later one. Pages and files show that picture, and
// nothing here can draw one.
func withDrawingPictures(p Post, versions []Post) Post {
	own := attachedFiles(p)
	p.Attachments = slices.Clone(p.Attachments)
	for _, f := range own {
		if len(p.Attachments) >= MaxAttachments {
			break
		}
		if !sceneFile(f) || !strings.Contains(p.SummaryHTML, FileScheme+f.SHA256) || drawingPicture(attachedFiles(p), f) != nil {
			continue
		}
		for i := range slices.Backward(versions) {
			if versions[i].Seq > p.Seq {
				continue
			}
			if picture := drawingPicture(attachedFiles(versions[i]), f); picture != nil {
				p.Attachments = append(p.Attachments, Attachment{Index: len(p.Attachments), File: picture})
				break
			}
		}
	}
	return p
}

// drawingPicture is the picture the apps keep beside a scene in a note, named
// after the scene's bytes.
func drawingPicture(files []media.FileRef, scene media.FileRef) *media.FileRef {
	i := slices.IndexFunc(files, func(f media.FileRef) bool {
		name, ok := strings.CutPrefix(f.Name, "drawing-"+scene.SHA256)
		return ok && (name == ".png" || name == ".webp") && media.KindOf(f.Type) == media.KindImage
	})
	if i < 0 {
		return nil
	}
	return &files[i]
}

// workVersion is a post's number as the apps' tabs count: posts that are only
// a question have none (0).
func workVersion(ctx context.Context, r Repo, post *Post) (int, error) {
	all, err := r.ListPosts(ctx, post.Owner, post.ThreadID)
	if err != nil {
		return 0, err
	}
	qs, err := r.ListQuestions(ctx, post.Owner, post.ThreadID)
	if err != nil {
		return 0, err
	}
	return 1 + slices.IndexFunc(withoutQuestions(all, qs), func(p Post) bool { return p.ID == post.ID }), nil
}

// reviewText asks for the owner's OK on post, by its title and number.
func reviewText(ctx context.Context, r Repo, title string, post *Post) (string, error) {
	n, err := workVersion(ctx, r, post)
	return ReviewQuestionFor(title, n), err
}

// ListPosts is in sequence order. A question alone doesn't start a new work version.
func (s *Service) workPosts(ctx context.Context, owner kernel.OwnerID, id string, all []Post) ([]Post, error) {
	qs, err := s.store.ListQuestions(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	return withoutQuestions(all, qs), nil
}

// withoutQuestions leaves out the posts that are only a question.
func withoutQuestions(all []Post, qs []Question) []Post {
	questions := questionPosts(all, qs)
	if len(questions) == 0 {
		return all
	}
	var posts []Post
	for _, p := range all {
		if !questions[p.ID] {
			posts = append(posts, p)
		}
	}
	return posts
}

// A rename applies to the latest work and any trailing questions.
func versionTitle(current string, chosen Post, work []Post) string {
	if len(work) > 0 && chosen.Seq < work[len(work)-1].Seq && chosen.Title != "" {
		return chosen.Title
	}
	return current
}

// postFiles are every file a post uses: attached ones and those its filled
// templates show. They are read from the stored view, as the copy's page
// reads them: the template may be one this server never had.
func postFiles(p Post) []media.FileRef {
	var out []media.FileRef
	for _, at := range p.Attachments {
		if at.File != nil {
			out = append(out, *at.File)
			continue
		}
		out = append(out, template.ViewFiles(at.View)...)
	}
	return out
}

// Only the question generated by a template counts, not a review or a follow-up about work.
func questionPosts(posts []Post, qs []Question) map[string]bool {
	type key struct{ session, post, retry string }
	generated := make(map[key]bool)
	for _, q := range qs {
		if !q.Review && q.PostID != "" {
			generated[key{q.SessionID, q.PostID, q.RetryID}] = true
		}
	}
	out := make(map[string]bool)
	for _, p := range posts {
		if questionPost(p.Attachments, generated[key{p.SessionID, p.ID, "post:" + p.RetryID}]) {
			out[p.ID] = true
		}
	}
	return out
}

// questionPost says whether a post with these attachments is only a
// question: a decision, or a single block whose template asked one (asked).
// Pages are work whatever is asked with them.
func questionPost(atts []Attachment, asked bool) bool {
	if len(atts) != 1 {
		return false
	}
	name := atts[0].Template
	return name == DecisionTemplate || name != "" && name != template.LayoutName && asked
}
