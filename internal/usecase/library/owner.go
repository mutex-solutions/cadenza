package library

import (
	"cmp"
	"context"
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Inbox lists the owner's threads across all machines, newest change first.
func (s *Service) Inbox(ctx context.Context, owner kernel.OwnerID, includeArchived bool) (ThreadList, error) {
	rows, err := s.store.ListThreads(ctx, owner, includeArchived, 500)
	if err != nil {
		return ThreadList{}, err
	}
	return toList(rows), nil
}

func postView(p Post) PostView {
	pv := PostView{Lang: p.Lang, ID: p.ID, Seq: p.Seq, Title: p.Title, Summary: p.Summary, SummaryHTML: p.SummaryHTML, CreatedAt: kernel.Millis(p.CreatedAt),
		Attachments: make([]AttachmentView, 0, len(p.Attachments))}
	for _, a := range p.Attachments {
		pv.Attachments = append(pv.Attachments, AttachmentView{Index: a.Index, Template: a.Template, Version: a.Version, Data: a.View, File: a.File})
	}
	return pv
}

// ThreadView is one thread with everything in it.
func (s *Service) ThreadView(ctx context.Context, owner kernel.OwnerID, id string) (ThreadView, error) {
	return s.threadView(ctx, owner, id, "")
}

// reader is the invited reader, or empty for the owner, as on posts and replies.
func (s *Service) threadView(ctx context.Context, owner kernel.OwnerID, id string, reader kernel.OwnerID) (ThreadView, error) {
	row, err := s.store.GetThreadRow(ctx, owner, id)
	if err != nil {
		return ThreadView{}, err
	}
	// The draft comes before the versions: when one is added in between, the
	// view has it beside the draft's older revision, and a save made from that
	// is refused. The other way round it would cover a version not shown.
	var draft *NoteDraft
	var titled *bool
	if row.OwnerMade() && row.Kind == librarydomain.KindCanvas {
		if draft, titled, err = s.noteDraft(ctx, owner, id); err != nil {
			return ThreadView{}, err
		}
	}
	posts, err := s.postsForRead(ctx, &row.Thread)
	if err != nil {
		return ThreadView{}, err
	}
	if row.OwnerMade() {
		row.Posts = len(posts)
	}
	qs, err := s.store.ListQuestions(ctx, owner, id)
	if err != nil {
		return ThreadView{}, err
	}
	reps, err := s.store.ListReplies(ctx, owner, id)
	if err != nil {
		return ThreadView{}, err
	}
	v := ThreadView{Thread: row.Summary(), Draft: draft, Titled: titled, Questions: []QuestionView{}, Replies: []ReplyView{}}
	if v.ArchivedBy, err = s.archivedBy(ctx, &row.Thread); err != nil {
		return ThreadView{}, err
	}
	who, err := s.threadRefs(ctx, owner, id, posts, qs, reps)
	if err != nil {
		return ThreadView{}, err
	}
	v.Posts = postViews(&row.Thread, posts, qs, who, reader)
	keys := map[string]string{}
	for i := range qs {
		qv := questionView(&qs[i])
		if qv.AskedBy, err = who.of(ctx, qs[i].SessionID); err != nil {
			return ThreadView{}, err
		}
		v.Questions = append(v.Questions, qv)
		keys[qs[i].ID] = qs[i].Detail.Key
	}
	if v.Replies, err = replyViews(ctx, reps, s.diffFiles(ctx, owner, posts...), keys, who, reader); err != nil {
		return ThreadView{}, err
	}
	return v, nil
}

func postViews(thread *Thread, posts []Post, qs []Question, who *refs, reader kernel.OwnerID) []PostView {
	out := make([]PostView, 0, len(posts))
	questions := questionPosts(posts, qs)
	for _, p := range posts {
		pv := withMaker(postView(p), p, thread)
		pv.SaveID = p.noteSaveID(reader)
		if by := who.seen[pv.MadeBy.SessionID]; by != nil {
			pv.MadeBy.Ended = by.Ended
		}
		pv.QuestionOnly, pv.RestoredFrom = questions[p.ID], p.RestoredFrom
		out = append(out, pv)
	}
	return out
}

// replyViews lists replies oldest first. Only the sender sees the receipt.
func replyViews(ctx context.Context, reps []Reply, files diffFiles, keys map[string]string, who *refs, reader kernel.OwnerID) ([]ReplyView, error) {
	out := []ReplyView{}
	answered := map[string]bool{} // replies come oldest first
	for i := range reps {
		r := &reps[i]
		again := r.Kind == librarydomain.ReplyAnswer && answered[r.QuestionID]
		if r.Kind == librarydomain.ReplyAnswer {
			answered[r.QuestionID] = true
		}
		spot, err := files.spot(r)
		if err != nil {
			return nil, err
		}
		rv := ReplyView{Response: Response{ID: r.ID, Kind: r.Kind, ThreadID: r.ThreadID, PostID: r.PostID,
			QuestionID: r.QuestionID, Correction: again, Choice: r.Choice, Text: r.Text, Verdict: r.Verdict, Spot: spot, Extra: r.Extra,
			Decision: r.Decision, Note: r.Note, Skipped: r.Skipped, Key: keys[r.QuestionID],
			Artifacts: r.Artifacts, CreatedAt: kernel.Millis(r.CreatedAt)}, AgentReply: r.AgentReply, Delivered: r.DeliveredAt != nil, AuthorID: r.Author, AuthorAgent: r.AuthorAgent,
		}
		for _, f := range r.Files {
			rv.Files = append(rv.Files, ResponseFile{FileRef: f})
		}
		if r.Author == reader && r.AuthorAgent == "" {
			rv.SendID = r.SendID
		}
		if r.AgentReplyAt != nil {
			rv.AgentReplyAt = kernel.Millis(*r.AgentReplyAt)
		}
		if rv.To, err = who.of(ctx, r.SessionID); err != nil {
			return nil, err
		}
		rv.SessionEnded = r.Kind == librarydomain.ReplyAnswer && (rv.To == nil || rv.To.Ended)
		out = append(out, rv)
	}
	return out, nil
}

// answeredPost is the version an answer to q is about: for a review the one
// the owner read. A spot the answer points at must be in it.
func (s *Service) answeredPost(ctx context.Context, r Repo, t *Thread, q *Question, prev *Reply, in AnswerInput) (string, error) {
	postID := q.PostID
	if q.Review {
		selected, err := s.checkReviewRound(ctx, r, t, q, prev, in)
		if err != nil {
			return "", err
		}
		postID = selected
	}
	return postID, checkAnswerSpot(ctx, r, t.Owner, postID, in)
}

// Answer answers an open question, or with in.Again corrects the answer the
// agent already has.
func (s *Service) Answer(ctx context.Context, owner kernel.OwnerID, questionID string, in AnswerInput) (ReplyOutput, error) {
	return s.AnswerAs(ctx, own(owner, ""), questionID, in)
}

// AnswerAs is Answer for who may edit the artifact. The first answer counts:
// a second one is refused with who was first. An invited person corrects only
// their own answer.
func (s *Service) AnswerAs(ctx context.Context, x Reach, questionID string, in AnswerInput) (ReplyOutput, error) {
	owner := x.owner
	if err := checkReplyBody(in.Text, in.Files); err != nil {
		return ReplyOutput{}, err
	}
	attached, err := attachedIDs(in.Artifacts)
	if err != nil {
		return ReplyOutput{}, err
	}
	var out ReplyOutput
	err = s.txWithFiles(ctx, x, withPreviews(in.Files), func(r Repo, rec *recorder, record files.RecordFiles) error {
		q, err := r.GetQuestion(ctx, owner, questionID)
		if err != nil {
			return err
		}
		to, err := answerSessions(ctx, r, q, in)
		if err != nil {
			return err
		}
		w, err := holdFor(ctx, r, x, holding{id: q.ThreadID, sessions: to, attached: attached})
		if err != nil {
			return err
		}
		now := s.clock.Now()
		if err := record(ctx, r); err != nil {
			return err
		}
		rep, err := s.answerIn(ctx, r, rec, w, q, answering{in: in, attached: attached, now: now})
		if err != nil {
			return err
		}
		out.Mentions = rep.mentions
		out.ReplyID, out.to = rep.ID, rep.SessionID
		return w.wrote(ctx, r, now)
	})
	return s.sentTo(ctx, x, out, err)
}

// answerSessions are the sessions an answer to q may go to, read before the
// locks: the one the owner names, else the one that asked, and for a
// correction the one that got the answer.
func answerSessions(ctx context.Context, r Repo, q *Question, in AnswerInput) ([]string, error) {
	ids := []string{cmp.Or(in.SessionID, q.SessionID)}
	if !in.Again {
		return ids, nil
	}
	prev, err := r.AnswerFor(ctx, q.Owner, q.ID)
	if kernel.Is(err, kernel.KindNotFound) {
		return ids, nil // correctable says why there is nothing to correct
	}
	if err != nil {
		return nil, err
	}
	return append(ids, prev.SessionID), nil
}

// answerRecipient is who an answer to q goes to: the session that got the
// answer it corrects, else the one that asked (recipient).
func (s *Service) answerRecipient(ctx context.Context, r Repo, t *Thread, q *Question, prev *Reply, in AnswerInput) (string, error) {
	if prev == nil {
		return recipient(ctx, r, t, s.clock.Now(), q.SessionID, in.SessionID)
	}
	if in.SessionID != "" && in.SessionID != prev.SessionID {
		return "", kernel.Invalid("a correction goes to the agent that got your first answer").
			WithFix("leave session_id out, or add a comment for the other agent")
	}
	return prev.SessionID, nil
}

// sentTo fills in who got the reply just sent.
func (s *Service) sentTo(ctx context.Context, x Reach, out ReplyOutput, err error) (ReplyOutput, error) {
	if err != nil || out.to == "" {
		return out, err
	}
	out.To, err = s.refs(x.owner).of(ctx, out.to)
	if !x.Owned() {
		out.To = agentOnly(out.To)
	}
	return out, err
}

// Dismiss closes a question without answering it.
func (s *Service) Dismiss(ctx context.Context, owner kernel.OwnerID, questionID string) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		q, err := r.GetQuestion(ctx, owner, questionID)
		if err != nil {
			return err
		}
		if err := q.Dismiss(now); err != nil {
			return err
		}
		if err := r.CloseQuestion(ctx, q); err != nil {
			return err
		}
		t, err := r.GetThread(ctx, owner, q.ThreadID)
		if err != nil {
			return err
		}
		if _, err = rec.add(ctx, ownerEvent(owner, eventlogdomain.EventQuestionChanged, t, q.ID, now)); err != nil {
			return err
		}
		l := t.did(ByPerson(owner), librarydomain.TraceDismissed, now).About(librarydomain.SubjectQuestion, q.ID)
		l.QuestionNo = q.Ordinal
		return rec.trace(ctx, l)
	})
}

// ArtifactTitle is the title of one of the owner's artifacts, or not found
// (links/resolve).
func (s *Service) ArtifactTitle(ctx context.Context, owner kernel.OwnerID, id string) (string, error) {
	row, err := s.store.GetThreadRow(ctx, owner, id)
	if err != nil {
		return "", err
	}
	return row.Title, nil
}

// checkSpot checks that a spot, if there is one, is on post p.
func checkSpot(spot *Spot, p *Post) error {
	if spot != nil && (spot.Attachment < 0 || spot.Attachment >= len(p.Attachments)) {
		return kernel.Invalid("spot points at attachment %d; the post has %d", spot.Attachment, len(p.Attachments))
	}
	return nil
}

// checkReplyKind checks what each kind of reply needs, and its extra data.
func checkReplyKind(in ReplyInput) error {
	// Stored with another kind it would tell the agent to go on, and change no status.
	if in.Verdict != "" && in.Kind != librarydomain.ReplyVerdict {
		return kernel.Invalid("a %s carries no verdict", in.Kind).WithFix("send the verdict as a reply of kind %q", librarydomain.ReplyVerdict)
	}
	switch in.Kind {
	case librarydomain.ReplyNote, librarydomain.ReplySketch:
		if in.Text == "" && len(in.Files) == 0 {
			return kernel.Invalid("a %s needs text or files", in.Kind)
		}
	case librarydomain.ReplyComment:
		if in.Text == "" {
			return kernel.Invalid("a comment needs text")
		}
		if in.Spot == nil {
			return kernel.Invalid("a comment needs a spot").WithFix("send a note for a comment on the whole post")
		}
	case librarydomain.ReplyVerdict:
		if in.Verdict != librarydomain.VerdictApprove && in.Verdict != librarydomain.VerdictRequestChanges {
			return kernel.Invalid("unknown verdict %q", in.Verdict)
		}
	default:
		return kernel.Invalid("unknown reply kind %q", in.Kind).
			WithFix("use note, comment, verdict or sketch; answer questions with the answer call")
	}
	if len(in.Extra) > 0 && !json.Valid(in.Extra) {
		return kernel.Invalid("extra is not valid JSON")
	}
	if len(in.Extra) > 64<<10 {
		return kernel.Invalid("extra is larger than 64 KB")
	}
	return nil
}

// MarkRead marks a thread read by the owner. If it was unread, their other
// devices are told.
func (s *Service) MarkRead(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		t, err := r.GetThreadForUpdate(ctx, owner, id)
		if err != nil {
			return err
		}
		unread := t.Unread()
		t.MarkRead(s.clock.Now())
		if err := r.UpdateThread(ctx, t); err != nil || !unread {
			return err
		}
		// It names no thread: apps that don't know it then ask for nothing again.
		_, err = rec.add(ctx, eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventDeviceChanged, RefID: id, At: t.ReadAt})
		return err
	})
}

// SetThreadStatus approves, archives or reopens a thread. Approving names
// the latest round's post so unseen work cannot be approved by mistake.
func (s *Service) SetThreadStatus(ctx context.Context, owner kernel.OwnerID, id string, in ThreadStatusInput) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		t, err := r.GetThreadForUpdate(ctx, owner, id)
		if err != nil {
			return err
		}
		if in.Status == librarydomain.ThreadApproved {
			if in.PostID == "" {
				return kernel.Invalid("approving an artifact needs the latest version's post_id").
					WithFix("send the post_id of the latest version")
			}
			if err := s.requireLatestPost(ctx, r, owner, t, in.PostID); err != nil {
				return err
			}
		}
		if err := setStatusByOwner(ctx, r, t, in.Status, now); err != nil {
			return err
		}
		if err := r.UpdateThread(ctx, t); err != nil {
			return err
		}
		if _, err = rec.add(ctx, ownerEvent(owner, eventlogdomain.EventThreadStatus, t, t.ID, now)); err != nil {
			return err
		}
		return rec.trace(ctx, t.did(ByPerson(owner), statusAction(in.Status), now))
	})
}

func checkReplyBody(text string, files []media.FileRef) error {
	if err := checkText("text", text, false, MaxReplyText); err != nil {
		return err
	}
	return checkReplyFiles(files)
}

// checkReplyFiles checks a reply's files before storage is asked for them.
func checkReplyFiles(files []media.FileRef) error {
	if len(files) > MaxReplyFiles {
		return kernel.Invalid("at most %d files per reply", MaxReplyFiles)
	}
	for _, f := range files {
		if f.Block != nil {
			return kernel.Invalid("attach the filled page without its block record")
		}
		if err := f.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// saveReply numbers a reply with its event and stores it, giving access to
// the artifacts it attaches.
func (s *Service) saveReply(ctx context.Context, rec *recorder, w held, rep, previous *Reply, questionNo int) error {
	r := rec.repo
	now := rep.CreatedAt
	if replyAction(rep) == librarydomain.TraceCommented {
		if err := s.countUse(ctx, r, w.by, MemberUse{Comments: 1}, now); err != nil {
			return err
		}
	}
	seq, err := rec.add(ctx, ownerEvent(rep.Owner, eventlogdomain.EventReplyAdded, w.t, rep.ID, now))
	if err != nil {
		return err
	}
	rep.Seq = seq
	if err := keepFiles(ctx, r, rep.Owner, withPreviews(rep.Files)); err != nil {
		return err
	}
	if err := r.CreateReply(ctx, rep); err != nil {
		return err
	}
	if err := traceReply(ctx, r, rec, w, rep, questionNo); err != nil {
		return err
	}
	// Take the attached artifacts' locks before the mention queue lock.
	if err := s.grantAttached(ctx, r, rec, w, rep); err != nil {
		return err
	}
	if w.by.Agent() {
		return nil // names in an agent's comment share nothing
	}
	return replyMentions(ctx, r, w.by.actor(), rep, previous)
}

func ownerEvent(owner kernel.OwnerID, kind string, t *Thread, ref string, at time.Time) eventlogdomain.Event {
	return eventlogdomain.Event{Owner: owner, Kind: kind, ThreadID: t.ID, RefID: ref, SessionID: t.SessionID, At: at}
}
