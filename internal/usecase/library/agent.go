package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Show saves a post. Files must already be uploaded. Repeating a call with
// the same retry id returns the first result without a duplicate.
func (s *Service) Show(ctx context.Context, a Actor, in ShowInput) (ShowOutput, error) {
	if err := checkShow(in); err != nil {
		return ShowOutput{}, err
	}
	if prev, err := s.store.GetPostByRetry(ctx, a.Owner, a.SessionID, in.RetryID); err == nil {
		return s.showOutput(ctx, a, prev)
	} else if !kernel.Is(err, kernel.KindNotFound) {
		return ShowOutput{}, err
	}
	plan, err := s.planPost(ctx, a, in)
	if err != nil {
		return ShowOutput{}, err
	}
	var out ShowOutput
	err = s.checked(ctx, a, in.ThreadID, func(g *gate) error {
		pl := *plan
		pl.target.gate = g
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			var err error
			out, err = s.postIn(ctx, r, rec, a, pl)
			return err
		})
	})
	if kernel.Is(err, kernel.KindConflict) {
		// A concurrent retry with the same retry id won the unique index.
		if prev, gerr := s.store.GetPostByRetry(ctx, a.Owner, a.SessionID, in.RetryID); gerr == nil {
			return s.showOutput(ctx, a, prev)
		}
	}
	return out, err
}

// planPost checks a post's content and files, before any transaction opens.
func (s *Service) planPost(ctx context.Context, a Actor, in ShowInput) (*postPlan, error) {
	if err := checkShow(in); err != nil {
		return nil, err
	}
	c, err := s.checkAttachments(ctx, a, in.Attachments)
	if err != nil {
		return nil, err
	}
	if err := c.withReview(in.Review); err != nil {
		return nil, err
	}
	if err := s.fileUse(a).checkUse(ctx, c.refs); err != nil {
		return nil, err
	}
	if err := s.files.ConfirmAgent(ctx, a.Owner, a.SessionID, c.refs); err != nil {
		return nil, err
	}
	post := &Post{ID: kernel.NewID("p"), Owner: a.Owner, Title: in.Title, Summary: in.Summary, SessionID: a.SessionID,
		RetryID: in.RetryID, CreatedAt: s.clock.Now(), Attachments: c.atts, Files: hashes(c.refs)}
	if in.Summary != "" {
		post.SummaryHTML = s.render.Render(in.Summary)
	}
	return &postPlan{in: in, post: post, files: c.refs, question: c.question,
		target: target{id: in.ThreadID, forceNew: in.NewThread, title: in.Title}}, nil
}

// postPlan is a checked post, ready to store.
type postPlan struct {
	in       ShowInput
	post     *Post
	files    []media.FileRef
	question *TemplateQuestion
	target   target
}

// onlyAsks says whether the post is only a question (questionPost).
func (pl postPlan) onlyAsks() bool {
	return questionPost(pl.post.Attachments, pl.question != nil && !pl.question.Review)
}

// savePost stores the post, and keeps its files from a purge.
func (pl postPlan) savePost(ctx context.Context, r Repo) error {
	if err := keepFiles(ctx, r, pl.post.Owner, pl.files); err != nil {
		return err
	}
	return r.CreatePost(ctx, pl.post)
}

// postThread is the thread the post goes to, whether it is new, and whether
// this session took it over from another.
func (s *Service) postThread(ctx context.Context, r Repo, a Actor, pl postPlan) (t *Thread, created, adopted bool, err error) {
	if pl.question != nil {
		if err := holdAsker(ctx, r, a, pl.target.id == ""); err != nil {
			return nil, false, false, err
		}
	}
	t, created, err = s.resolveThread(ctx, r, a, pl.target)
	if err != nil {
		return nil, false, false, err
	}
	return t, created, !created && t.Adopt(a), nil
}

// postIn stores the post inside the transaction: its thread, the post, and
// the question a template asks.
func (s *Service) postIn(ctx context.Context, r Repo, rec *recorder, a Actor, pl postPlan) (ShowOutput, error) {
	now, post := pl.post.CreatedAt, pl.post
	t, created, adopted, err := s.postThread(ctx, r, a, pl)
	if err != nil {
		return ShowOutput{}, err
	}
	if post.Seq, err = t.AddPost(now); err != nil {
		return ShowOutput{}, err
	}
	post.ThreadID = t.ID
	post.Question = pl.onlyAsks()
	if err := s.saveThread(ctx, r, rec, a, t, created); err != nil {
		return ShowOutput{}, err
	}
	if err := pl.savePost(ctx, r); err != nil {
		return ShowOutput{}, err
	}
	if _, err := rec.add(ctx, s.event(a, eventlogdomain.EventPostAdded, t.ID, post.ID, now)); err != nil {
		return ShowOutput{}, err
	}
	if adopted {
		if err := r.MoveUndelivered(ctx, a.Owner, t.ID, a.SessionID); err != nil {
			return ShowOutput{}, err
		}
	}
	out := ShowOutput{ThreadID: t.ID, PostID: post.ID, URL: s.threadURL(t.ID)}
	var asked *Question
	if pl.question != nil {
		text := pl.question.Text
		if pl.question.NameVersion {
			text = ReviewQuestionFor(pl.in.Title, post.Seq)
		}
		q, err := s.newQuestion(ctx, r, rec, a, t, questionSpec{postID: post.ID, text: text, choices: pl.question.Choices,
			waiting: true, review: pl.question.Review, notify: pl.in.Notify, retryID: "post:" + pl.in.RetryID, at: now})
		if err != nil {
			return ShowOutput{}, err
		}
		asked = q
		out.QuestionID = q.ID
	}
	var replacement *Question
	if asked != nil && asked.Review {
		replacement = asked
	}
	if err := s.closeEarlierReviews(ctx, r, rec, a, t, earlierReviews{replacement: replacement, replacedBy: post.ID,
		keep: pl.in.replaces, now: now}); err != nil {
		return ShowOutput{}, err
	}
	return out, nil
}

type earlierReviews struct {
	replacement *Question
	replacedBy  string // the new post, when no replacement question exists
	keep        string // the question the ask that follows this post closes itself
	now         time.Time
}

// closeEarlierReviews closes open reviews from older rounds so they cannot
// stay open forever after a newer round; they point at the new review
// question, or the new post when that round asked no review.
func (s *Service) closeEarlierReviews(ctx context.Context, r Repo, rec *recorder, a Actor, t *Thread, in earlierReviews) error {
	if t.OpenQuestions == 0 {
		return nil
	}
	qs, err := r.ListOpenReviews(ctx, a.Owner, t.ID)
	if err != nil {
		return err
	}
	for i := range qs {
		q := &qs[i]
		if !q.Open() || !q.Review || q.ID == in.keep || (in.replacement != nil && q.ID == in.replacement.ID) {
			continue
		}
		if in.replacement != nil {
			if err := s.replace(ctx, r, rec, a, q, in.replacement); err != nil {
				return err
			}
			continue
		}
		if err := q.ReplaceWith(in.replacedBy, in.now); err != nil {
			return err
		}
		if err := r.CloseQuestion(ctx, q); err != nil {
			return err
		}
		if _, err := rec.add(ctx, s.event(a, eventlogdomain.EventQuestionChanged, t.ID, q.ID, in.now)); err != nil {
			return err
		}
	}
	return nil
}

// checkShow checks a post's fields before anything is looked up.
func checkShow(in ShowInput) error {
	if err := checkText("title", in.Title, true, MaxTitle); err != nil {
		return err
	}
	if err := checkText("summary", in.Summary, false, MaxSummary); err != nil {
		return err
	}
	if err := checkText("retry_id", in.RetryID, true, MaxRetryID); err != nil {
		return err
	}
	if len(in.Attachments) == 0 || len(in.Attachments) > MaxAttachments {
		return kernel.Invalid("a post needs 1 to %d attachments, got %d", MaxAttachments, len(in.Attachments)).
			WithFix("pass --template with --data, or one or more files")
	}
	return nil
}

// checked is a post's attachments after checking: what to store, the files
// they use, the question a template asks, if any, and whether a template
// asks for review by default.
type checked struct {
	atts     []Attachment
	refs     []media.FileRef
	question *TemplateQuestion
	review   bool
}

// withReview adds the review question a post asks for: with --review,
// or by its template's default. A post that already asks a question can't
// ask for review too; a template's default then gives way.
func (c *checked) withReview(asked bool) error {
	if !asked && !c.review {
		return nil
	}
	if c.question != nil {
		if asked {
			return kernel.Invalid("this post already asks a question, so it can't also ask for review").
				WithFix("leave out --review, or post the options in a separate post")
		}
		return nil
	}
	c.question = &TemplateQuestion{Text: ReviewQuestion, Review: true, NameVersion: true}
	return nil
}

// checkAttachments checks every attachment and collects its files, before
// any transaction opens.
func (s *Service) checkAttachments(ctx context.Context, a Actor, in []AttachmentInput) (checked, error) {
	c := checked{atts: make([]Attachment, len(in))}
	for i, at := range in {
		switch {
		case at.Template != "" && at.File != nil:
			return c, kernel.Invalid("attachment %d has both a template and a file", i+1).WithFix("send one or the other")
		case at.Template != "":
			if err := s.checkTemplate(ctx, a, i, at, &c); err != nil {
				return c, err
			}
		case at.File != nil:
			if err := at.File.Validate(); err != nil {
				return c, err
			}
			f := *at.File
			c.atts[i] = Attachment{Index: i, File: &f}
			c.addFile(f)
		default:
			return c, kernel.Invalid("attachment %d is empty", i+1).WithFix("give it a template or a file")
		}
	}
	return c, nil
}

// checkTemplate checks attachment i, a filled template, into c.
func (s *Service) checkTemplate(ctx context.Context, a Actor, i int, at AttachmentInput, c *checked) error {
	tc, err := s.templates.Check(ctx, a.Owner, at.Template, at.Version, at.Data)
	if err != nil {
		return err
	}
	c.atts[i] = Attachment{Index: i, Template: at.Template, Version: tc.Version, Data: at.Data, View: tc.View}
	for _, f := range tc.Files {
		c.addFile(f)
	}
	c.review = c.review || tc.Review
	if tc.Question == nil {
		return nil
	}
	if c.question != nil {
		return kernel.Invalid("a post can ask only one question").WithFix("use one options attachment per post")
	}
	c.question = tc.Question
	return nil
}

// addFile adds a file and its preview, if it has one.
func (c *checked) addFile(f media.FileRef) {
	c.refs = append(c.refs, f)
	if f.PreviewSHA256 != "" {
		c.refs = append(c.refs, previewRef(f))
	}
}

func hashes(refs []media.FileRef) []string {
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		out = append(out, r.SHA256)
	}
	return out
}

func (s *Service) showOutput(ctx context.Context, a Actor, p *Post) (ShowOutput, error) {
	out := ShowOutput{ThreadID: p.ThreadID, PostID: p.ID, URL: s.threadURL(p.ThreadID)}
	q, err := s.store.GetQuestionByRetry(ctx, a.Owner, a.SessionID, "post:"+p.RetryID)
	if err == nil {
		out.QuestionID, out.QuestionStatus = q.ID, q.closedStatus()
	} else if !kernel.Is(err, kernel.KindNotFound) {
		return out, err
	}
	return out, nil
}

// previewRef is the stored preview of an image. Its size is not in the post,
// so it is confirmed with size 0 (any size).
func previewRef(f media.FileRef) media.FileRef {
	return media.FileRef{SHA256: f.PreviewSHA256, Type: media.TypeWebP, Name: "preview-" + f.Name}
}

// target is the thread a post or question goes to: the one the agent named
// (checked against policy), a forced new one, or the session's latest.
type target struct {
	id       string
	forceNew bool
	// anyLatest continues the session's latest open thread whatever its
	// title: a question about it asked without context from inside the
	// server (agents always name the artifact or post a decision).
	anyLatest bool
	title     string // for a new thread
	gate      *gate
}

// resolveThread picks the thread for a post or question:
// an explicit thread id the agent may continue, a forced new thread, or the
// session's latest open thread, else a new one.
func (s *Service) resolveThread(ctx context.Context, r Repo, a Actor, tg target) (*Thread, bool, error) {
	switch {
	case tg.id != "" && tg.forceNew:
		return nil, false, kernel.Invalid("thread_id and new_thread cannot be used together")
	case tg.id != "":
		t, err := getThreadForUpdate(ctx, r, a, tg.id)
		if err != nil {
			return nil, false, err
		}
		if err := continuable(tg.gate, a, t, tg.id); err != nil {
			return nil, false, err
		}
		if t != nil && !t.Open() {
			return nil, false, kernel.Conflict("artifact %s is archived", tg.id).WithFix("post without --artifact, which starts a new artifact")
		}
		return t, false, nil
	case tg.forceNew:
	default:
		// New work is a new artifact: nothing is guessed from titles. Agents
		// name the artifact with --artifact to add a version; only the
		// server's own context-free questions continue.
		if tg.anyLatest {
			t, err := latestOpenForUpdate(ctx, r, a)
			if err == nil {
				return t, false, nil
			}
			if !kernel.Is(err, kernel.KindNotFound) {
				return nil, false, err
			}
		}
	}
	if tg.title == "" {
		return nil, false, kernel.Invalid("a new artifact needs a title").WithFix("give the post a title")
	}
	return NewThread(a, tg.title, s.clock.Now()), true, nil
}

// saveThread stores a thread a post or question just went to: a new one
// with its thread.created event, else its changes.
func (s *Service) saveThread(ctx context.Context, r Repo, rec *recorder, a Actor, t *Thread, created bool) error {
	if !created {
		return r.UpdateThread(ctx, t)
	}
	if err := r.LockOwner(ctx, a.Owner); err != nil {
		return err
	}
	if err := s.checkQuota(ctx, r, a.Owner); err != nil {
		return err
	}
	if err := r.CreateThread(ctx, t); err != nil {
		return err
	}
	_, err := rec.add(ctx, s.event(a, eventlogdomain.EventThreadCreated, t.ID, t.ID, t.UpdatedAt))
	return err
}

// checkQuota refuses a new artifact over the account's limit. The count is
// read in the transaction that adds the artifact.
func (s *Service) checkQuota(ctx context.Context, r Repo, owner kernel.OwnerID) error {
	limit := int64(0)
	if s.quota != nil {
		limit = s.quota.ArtifactLimit(owner)
	}
	if limit <= 0 {
		return nil
	}
	n, err := r.CountThreads(ctx, owner)
	if err != nil || n < limit {
		return err
	}
	return kernel.Forbidden("this account has reached its limit of %d artifacts", limit).
		WithFix("delete old ones, or ask the server's admins for more")
}

// latestOpenForUpdate locks the session's latest open thread before reading
// its sequence, retrying when it changes hands between the two reads.
func latestOpenForUpdate(ctx context.Context, r Repo, a Actor) (*Thread, error) {
	for range 3 {
		t, err := r.LatestOpenThread(ctx, a.Owner, a.SessionID)
		if err != nil {
			return nil, err
		}
		locked, err := r.GetThreadForUpdate(ctx, a.Owner, t.ID)
		if kernel.Is(err, kernel.KindNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if locked.Open() && locked.SessionID == a.SessionID {
			return locked, nil
		}
	}
	return nil, kernel.NotFound("the session has no open artifact")
}

func (s *Service) event(a Actor, kind, threadID, ref string, at time.Time) eventlogdomain.Event {
	return eventlogdomain.Event{Owner: a.Owner, Kind: kind, ThreadID: threadID, RefID: ref, SessionID: a.SessionID, At: at}
}

func toList(rows []ThreadRow) ThreadList {
	out := ThreadList{Threads: make([]ThreadSummary, 0, len(rows))}
	for _, r := range rows {
		out.Threads = append(out.Threads, r.Summary())
	}
	return out
}

// toResponse converts a reply to what the agent receives, with signed links
// for its files.
func (s *Service) toResponse(ctx context.Context, owner kernel.OwnerID, r *Reply, q *Question) (Response, error) {
	out := Response{ID: r.ID, Kind: r.Kind, ThreadID: r.ThreadID, PostID: r.PostID, QuestionID: r.QuestionID,
		Choice: r.Choice, Text: r.Text, Verdict: r.Verdict, Spot: r.Spot, Extra: r.Extra, Artifacts: r.Artifacts,
		CreatedAt: kernel.Millis(r.CreatedAt)}
	if q != nil {
		out.Question = q.Text
	}
	prev, err := earlierAnswer(ctx, s.store, r)
	if err != nil {
		return out, err
	}
	out.Correction = prev != nil
	for _, f := range r.Files {
		u, err := s.files.DownloadURL(ctx, owner, f.SHA256, f.Name)
		if err != nil {
			return out, err
		}
		out.Files = append(out.Files, ResponseFile{FileRef: f, URL: u.URL})
	}
	return out, nil
}

func firstLine(s string, limit int) string {
	for i, c := range s {
		if c == '\n' {
			s = s[:i]
			break
		}
	}
	return clipRunes(s, limit)
}

func clipRunes(s string, limit int) string {
	n := 0
	for i := range s {
		if n == limit {
			return s[:i]
		}
		n++
	}
	return s
}
