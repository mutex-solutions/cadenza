package library

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/artifactlang"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// Show saves a post. Files must already be uploaded. Repeating a call with
// the same retry id returns the first result without a duplicate.
func (s *Service) Show(ctx context.Context, a Actor, in ShowInput) (ShowOutput, error) {
	if err := checkShow(in); err != nil {
		return ShowOutput{}, err
	}
	if prev, err := s.store.GetPostByRetry(ctx, a.Owner, a.SessionID, in.RetryID, in.PriorRetryIDs...); err == nil {
		return s.showOutput(ctx, a, prev, in.Title)
	} else if !kernel.Is(err, kernel.KindNotFound) {
		return ShowOutput{}, err
	}
	plan, err := s.planPost(ctx, a, in)
	var out ShowOutput
	if err == nil {
		err = s.checked(ctx, a, func(g *gate) error {
			pl := *plan
			pl.target.gate = g
			if err := s.prepareEdit(ctx, a, &pl); err != nil {
				return err
			}
			return s.tx(ctx, func(r Repo, rec *recorder) error {
				var err error
				out, err = s.postIn(ctx, r, rec, a, pl)
				return err
			})
		})
	}
	if kernel.Is(err, kernel.KindConflict) || kernel.Is(err, kernel.KindForbidden) {
		// A concurrent retry with the same retry id won the unique index, or
		// took the account's last place.
		if prev, gerr := s.store.GetPostByRetry(ctx, a.Owner, a.SessionID, in.RetryID); gerr == nil {
			return s.showOutput(ctx, a, prev, in.Title)
		}
	}
	if err != nil {
		return ShowOutput{}, err
	}
	nobodyAsked(plan.post, &out)
	s.sayNamesLeft(ctx, plan.post, &out)
	return out, nil
}

// planPost checks attachments and questions after the caller checks the post fields.
func (s *Service) planPost(ctx context.Context, a Actor, in ShowInput) (*postPlan, error) {
	c, err := s.checkAttachments(ctx, a, in.Attachments)
	if err != nil {
		return nil, err
	}
	if err := checkPostQuestions(in.Questions, c.question != nil); err != nil {
		return nil, err
	}
	if err := c.withReview(in.Review); err != nil {
		return nil, err
	}
	use := s.fileUse(a)
	if err := use.checkUse(ctx, c.refs); err != nil {
		return nil, err
	}
	if in.ThreadID == "" && len(c.refs) > 0 {
		made := func() error {
			_, err := s.store.GetPostByRetry(ctx, a.Owner, a.SessionID, in.RetryID)
			return err
		}
		if err := s.roomUnlessMade(ctx, a.Owner, made); err != nil {
			return nil, err
		}
	}
	in.Title = textform.Title(in.Title)
	post := &Post{ID: kernel.NewID("p"), Owner: a.Owner, Title: in.Title, Lang: in.Lang, Summary: in.Summary, SessionID: a.SessionID,
		RetryID: in.RetryID, CreatedAt: s.clock.Now(), Attachments: c.atts, Files: hashes(c.refs),
		BaseSeq: in.BaseVersion, ByAgent: a.Agent, ByMachine: a.MachineName}
	if in.Summary != "" {
		post.SummaryHTML = s.render.Render(in.Summary)
	}
	plan := &postPlan{in: in, post: post, question: c.question, target: target{id: in.ThreadID, forceNew: in.NewThread, title: in.Title}}
	if err := s.beforePostDrawings(ctx, a, plan); err != nil {
		return nil, err
	}
	if singleScene(post) {
		if err := s.agentScene(ctx, use, post); err != nil {
			return nil, err
		}
	}
	if err := s.confirmPostFiles(ctx, use, &c, post); err != nil {
		return nil, err
	}
	// Only a canvas needs the mixed post's scenes to be self-contained.
	// A lone scene was checked above, before confirming the upload.
	if in.ThreadID != "" && !singleScene(post) {
		plan.noteDrawingErr = s.checkNoteDrawings(ctx, attachedFiles(*post))
	}
	plan.files, plan.undrawn = c.refs, undrawn(post)
	return plan, nil
}

func (s *Service) confirmPostFiles(ctx context.Context, use *fileUse, c *checked, post *Post) error {
	a := use.a
	if err := s.files.ConfirmAgent(ctx, a.Owner, a.SessionID, c.refs); err != nil {
		return err
	}
	if err := use.checkFirst(ctx); err != nil {
		return err
	}
	for _, g := range c.generated {
		if err := s.storeBlock(ctx, a.Owner, g); err != nil {
			return err
		}
		c.refs = append(c.refs, g.ref)
		post.Files = append(post.Files, g.ref.SHA256)
	}
	return nil
}

// postPlan is a checked post, ready to store.
type postPlan struct {
	canvasSeq      int
	canvasErr      error
	noteDrawingErr error
	in             ShowInput
	post           *Post
	files          []media.FileRef
	question       *TemplateQuestion
	target         target
	undrawn        string // what undrawn says of the post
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

// storePost stores the post. A version of the owner's canvas becomes the
// text the owner's editor goes on from.
func (s *Service) storePost(ctx context.Context, r Repo, rec *recorder, to placed, pl postPlan) error {
	if err := pl.savePost(ctx, r); err != nil || to.created || !to.t.OwnerMade() {
		return err
	}
	return s.followVersion(ctx, r, rec, to.t, pl.post, false)
}

// placed is the thread a post or question goes to.
type placed struct {
	t       *Thread
	created bool
	hand    hand
}

// place finds the thread tg names. It stays with the session that made it,
// whoever writes to it: nothing moves to another session.
func (s *Service) place(ctx context.Context, r Repo, a Actor, tg target) (placed, error) {
	t, created, h, err := s.resolveThread(ctx, r, a, tg)
	return placed{t: t, created: created, hand: h}, err
}

// postThread is the thread the post goes to, with its session held.
func (s *Service) postThread(ctx context.Context, r Repo, a Actor, tg target) (placed, error) {
	if err := holdSession(ctx, r, a, tg.id == ""); err != nil {
		return placed{}, err
	}
	return s.place(ctx, r, a, tg)
}

// postIn stores the post inside the transaction: its thread, the post, and
// the question a template asks.
func (s *Service) postIn(ctx context.Context, r Repo, rec *recorder, a Actor, pl postPlan) (ShowOutput, error) {
	to, err := s.postThread(ctx, r, a, pl.target)
	if err != nil {
		return ShowOutput{}, err
	}
	out, err := s.postTo(ctx, r, rec, a, to, pl)
	if err != nil {
		return ShowOutput{}, err
	}
	return out, markPostUsed(ctx, r, pl.post)
}

// postTo is postIn for a caller that has found and locked the thread, and
// goes on with it: to.t is then the thread as the post left it.
func (s *Service) postTo(ctx context.Context, r Repo, rec *recorder, a Actor, to placed, pl postPlan) (ShowOutput, error) {
	now, post := pl.post.CreatedAt, pl.post
	t, created := to.t, to.created
	if err := s.checkVersion(ctx, r, a, to, &pl); err != nil {
		return ShowOutput{}, err
	}
	seq, err := t.AddPost(now)
	if err != nil {
		return ShowOutput{}, err
	}
	post.Seq = seq
	post.ThreadID = t.ID
	post.Question = pl.onlyAsks()
	post.ByGrant = to.hand == handEdit
	if err := s.saveThread(ctx, r, rec, a, t, created); err != nil {
		return ShowOutput{}, err
	}
	if err := s.storePost(ctx, r, rec, to, pl); err != nil {
		return ShowOutput{}, err
	}
	if err := s.recordPost(ctx, r, rec, a, t, post); err != nil {
		return ShowOutput{}, err
	}
	out := ShowOutput{ThreadID: t.ID, PostID: post.ID, URL: s.threadURL(t.ID), Version: post.version(), NoNames: !hasAt(mentionTexts(post)),
		Warnings: append(keptName(post, pl.in.Title), undrawnWarning(pl.undrawn, t.ID)...)}
	asked, sent, err := s.postQuestions(ctx, r, rec, a, t, pl)
	if err != nil {
		return ShowOutput{}, err
	}
	if asked != nil {
		out.QuestionID = asked.ID
	}
	var replacement *Question
	if asked != nil && asked.Review {
		replacement = asked
	}
	if err := s.closeEarlierReviews(ctx, r, rec, a, t, earlierReviews{replacement: replacement, replacedBy: post.ID,
		keep: pl.in.replaces, now: now}); err != nil {
		return ShowOutput{}, err
	}
	return out, s.askedNow(ctx, r, a, posted{t: t, p: post, sent: sent}, &out)
}

// recordPost writes down that the post was made: the version its author has
// now seen, the event and the line of the trace.
func (s *Service) recordPost(ctx context.Context, r Repo, rec *recorder, a Actor, t *Thread, post *Post) error {
	now := post.CreatedAt
	if v := post.version(); v > 0 && post.ByGrant {
		// checkVersion made sure the session has seen the versions before it.
		if err := r.RecordRead(ctx, a.Owner, a.SessionID, ReadVersion{ArtifactID: t.ID, Version: v}, now); err != nil {
			return err
		}
	}
	if _, err := rec.add(ctx, s.event(a, eventlogdomain.EventPostAdded, t.ID, post.ID, now)); err != nil {
		return err
	}
	return tracePost(ctx, rec, t, byAgent(a), post)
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
		ev := s.event(a, eventlogdomain.EventQuestionChanged, t.ID, q.ID, in.now)
		if err := closeReview(ctx, r, rec, q, in.replacedBy, ev); err != nil {
			return err
		}
	}
	return nil
}

// checkShow checks a post's fields before anything is looked up.
func checkShow(in ShowInput) error {
	if err := artifactlang.Check(in.Lang); err != nil {
		return err
	}
	if err := checkTitle(textform.Compose(in.Title), true); err != nil {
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
	generated []generatedBlock
	atts      []Attachment
	refs      []media.FileRef
	question  *TemplateQuestion
	review    bool
	pages     bool // an attachment has pages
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

// showOutput is what the call that made p with the title sent returned, for a
// retry. A session that may no longer read the artifact gets the bare receipt:
// that p is stored, where, and as which version.
func (s *Service) showOutput(ctx context.Context, a Actor, p *Post, sent string) (ShowOutput, error) {
	out := ShowOutput{ThreadID: p.ThreadID, PostID: p.ID, URL: s.threadURL(p.ThreadID), Version: p.version(), NoNames: !hasAt(mentionTexts(p))}
	if reads, err := s.stillReads(ctx, a, p.ThreadID); err != nil || !reads {
		return out, err
	}
	out.Warnings = append(keptName(p, sent), undrawnWarning(undrawn(p), p.ThreadID)...)
	q, err := s.store.GetQuestionByRetry(ctx, a.Owner, a.SessionID, "post:"+p.RetryID)
	if err == nil {
		out.QuestionID, out.QuestionStatus = q.ID, q.closedStatus()
	} else if !kernel.Is(err, kernel.KindNotFound) {
		return out, err
	}
	if err := s.asked(ctx, s.store, a, p, &out); err != nil {
		return out, err
	}
	nobodyAsked(p, &out)
	s.sayNamesLeft(ctx, p, &out)
	return out, nil
}

// sayNamesLeft sets out.NamesLeft. The post is stored: that it can't be told
// now is no failure.
func (s *Service) sayNamesLeft(ctx context.Context, p *Post, out *ShowOutput) {
	left, err := namesLeft(ctx, s.store, p)
	if err != nil {
		s.log.WarnContext(ctx, "telling which names of a post were not looked up", "post", p.ID, "err", err)
	}
	out.NamesLeft = left
}

// previewRef is the stored preview of an image. Its size is not in the post,
// so it is confirmed with size 0 (any size).
func previewRef(f media.FileRef) media.FileRef {
	return media.FileRef{SHA256: f.PreviewSHA256, Type: media.TypeWebP, Name: "preview-" + f.Name}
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
func (s *Service) toResponse(ctx context.Context, owner kernel.OwnerID, r *Reply, q *Question, files diffFiles) (Response, error) {
	out := Response{ID: r.ID, Kind: r.Kind, ThreadID: r.ThreadID, PostID: r.PostID, QuestionID: r.QuestionID,
		Choice: r.Choice, Verdict: r.Verdict, Extra: r.Extra, Artifacts: r.Artifacts,
		Decision: r.Decision, Skipped: r.Skipped, SendID: r.SendID, CreatedAt: kernel.Millis(r.CreatedAt)}
	// An agent can group an invited person's replies without seeing their receipt.
	if r.Author != "" && r.SendID != "" {
		out.SendID = kernel.HashSecret(string(r.Author) + ":" + r.SendID)
	}
	var err error
	if out.Spot, err = files.told(r); err != nil {
		return out, err
	}
	if out.From, err = s.sayersTo(owner).of(ctx, r.Author, r.AuthorAgent); err != nil {
		return out, err
	}
	out.Text, out.Note = said(out.From, r)
	if q != nil {
		out.Question, out.Key = q.Text, q.Detail.Key
	}
	prev, err := earlierAnswer(ctx, s.store, r)
	if err != nil {
		return out, err
	}
	out.Correction = prev != nil
	out.Files, err = s.signedFiles(ctx, owner, r.Files)
	return out, err
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return textform.Compose(s)
}
