package library

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Inbox lists the owner's threads across all machines, newest change first.
func (s *Service) Inbox(ctx context.Context, owner kernel.OwnerID, includeArchived bool) (ThreadList, error) {
	rows, err := s.store.ListThreads(ctx, owner, "", includeArchived, 500)
	if err != nil {
		return ThreadList{}, err
	}
	return toList(rows), nil
}

func postView(p Post) PostView {
	pv := PostView{ID: p.ID, Seq: p.Seq, Title: p.Title, Summary: p.Summary, SummaryHTML: p.SummaryHTML, CreatedAt: kernel.Millis(p.CreatedAt),
		Attachments: make([]AttachmentView, 0, len(p.Attachments))}
	for _, a := range p.Attachments {
		pv.Attachments = append(pv.Attachments, AttachmentView{Index: a.Index, Template: a.Template, Version: a.Version, Data: a.View, File: a.File})
	}
	return pv
}

// ThreadView is one thread with everything in it.
func (s *Service) ThreadView(ctx context.Context, owner kernel.OwnerID, id string) (ThreadView, error) {
	row, err := s.store.GetThreadRow(ctx, owner, id)
	if err != nil {
		return ThreadView{}, err
	}
	posts, err := s.store.ListPosts(ctx, owner, id)
	if err != nil {
		return ThreadView{}, err
	}
	qs, err := s.store.ListQuestions(ctx, owner, id)
	if err != nil {
		return ThreadView{}, err
	}
	reps, err := s.store.ListReplies(ctx, owner, id)
	if err != nil {
		return ThreadView{}, err
	}
	ended, err := s.endedSessions(ctx, owner, reps)
	if err != nil {
		return ThreadView{}, err
	}
	v := ThreadView{Thread: row.Summary(), Posts: []PostView{}, Questions: []QuestionView{}, Replies: []ReplyView{}}
	questions := questionPosts(posts, qs)
	for _, p := range posts {
		pv := postView(p)
		pv.QuestionOnly = questions[p.ID]
		v.Posts = append(v.Posts, pv)
	}
	for _, q := range qs {
		v.Questions = append(v.Questions, QuestionView{ID: q.ID, PostID: q.PostID, TextHTML: q.TextHTML, Choices: q.Choices,
			Waiting: q.Waiting, Status: q.Status, ReplacedBy: q.ReplacedBy, Review: q.Review, CreatedAt: kernel.Millis(q.CreatedAt)})
	}
	answered := map[string]bool{} // replies come oldest first
	for i := range reps {
		r := &reps[i]
		again := r.Kind == librarydomain.ReplyAnswer && answered[r.QuestionID]
		if r.Kind == librarydomain.ReplyAnswer {
			answered[r.QuestionID] = true
		}
		rv := ReplyView{Response: Response{ID: r.ID, Kind: r.Kind, ThreadID: r.ThreadID, PostID: r.PostID,
			QuestionID: r.QuestionID, Correction: again, Choice: r.Choice, Text: r.Text, Verdict: r.Verdict, Spot: r.Spot, Extra: r.Extra,
			Artifacts: r.Artifacts, CreatedAt: kernel.Millis(r.CreatedAt)}, AgentReply: r.AgentReply, Delivered: r.DeliveredAt != nil,
			SessionEnded: r.Kind == librarydomain.ReplyAnswer && ended[r.SessionID]}
		for _, f := range r.Files {
			rv.Files = append(rv.Files, ResponseFile{FileRef: f})
		}
		if r.AgentReplyAt != nil {
			rv.AgentReplyAt = kernel.Millis(*r.AgentReplyAt)
		}
		v.Replies = append(v.Replies, rv)
	}
	return v, nil
}

// Answer answers an open question, or with in.Again corrects the answer the
// agent already has.
func (s *Service) Answer(ctx context.Context, owner kernel.OwnerID, questionID string, in AnswerInput) (ReplyOutput, error) {
	if err := s.checkReplyBody(ctx, owner, in.Text, in.Files); err != nil {
		return ReplyOutput{}, err
	}
	attached, err := attachedIDs(in.Artifacts)
	if err != nil {
		return ReplyOutput{}, err
	}
	now := s.clock.Now()
	var out ReplyOutput
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		q, err := r.GetQuestion(ctx, owner, questionID)
		if err != nil {
			return err
		}
		w, err := hold(ctx, r, owner, q.ThreadID, attached)
		if err != nil {
			return err
		}
		t := w.t
		prev, err := correctable(ctx, r, t, q, in, now)
		if err != nil {
			return err
		}
		postID := q.PostID
		if q.Review {
			selected, err := s.checkReviewRound(ctx, r, t, q, prev, in)
			if err != nil {
				return err
			}
			postID = selected
		}
		if err := checkAnswerSpot(ctx, r, owner, postID, in); err != nil {
			return err
		}
		if prev != nil {
			err = q.Correct(in, now)
		} else if err = answerQuestion(q, in, now); err == nil {
			err = r.CloseQuestion(ctx, q)
		}
		if err != nil {
			return err
		}
		if err := s.applyReview(ctx, r, rec, t, reviewed{q, postID, in.Verdict}, now); err != nil {
			return err
		}
		rep := &Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: q.ThreadID, PostID: postID, QuestionID: q.ID,
			SessionID: t.SessionID, Kind: librarydomain.ReplyAnswer, Choice: in.Choice, Text: in.Text, Verdict: in.Verdict, Spot: in.Spot, Files: in.Files,
			Artifacts: attached,
			CreatedAt: now}
		if err := s.saveReply(ctx, r, rec, t, rep, now); err != nil {
			return err
		}
		if _, err := rec.add(ctx, ownerEvent(owner, eventlogdomain.EventQuestionChanged, t, q.ID, now)); err != nil {
			return err
		}
		out.ReplyID = rep.ID
		return nil
	})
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
		_, err = rec.add(ctx, ownerEvent(owner, eventlogdomain.EventQuestionChanged, t, q.ID, now))
		return err
	})
}

// AddReply is a note, verdict, pinned comment or sketch on a post.
func (s *Service) AddReply(ctx context.Context, owner kernel.OwnerID, in ReplyInput) (ReplyOutput, error) {
	if err := checkReplyKind(in); err != nil {
		return ReplyOutput{}, err
	}
	if err := s.checkReplyBody(ctx, owner, in.Text, in.Files); err != nil {
		return ReplyOutput{}, err
	}
	attached, err := attachedIDs(in.Artifacts)
	if err != nil {
		return ReplyOutput{}, err
	}
	now := s.clock.Now()
	var out ReplyOutput
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		p, err := r.GetPost(ctx, owner, in.PostID)
		if err != nil {
			return err
		}
		if err := checkSpot(in.Spot, p); err != nil {
			return err
		}
		w, err := hold(ctx, r, owner, p.ThreadID, attached)
		if err != nil {
			return err
		}
		t := w.t
		if in.Kind == librarydomain.ReplyVerdict {
			if err := s.requireLatestPost(ctx, r, owner, t, p.ID); err != nil {
				return err
			}
			if err := s.setVerdict(ctx, r, rec, t, in.Verdict, now); err != nil {
				return err
			}
		}
		rep := &Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: t.ID, PostID: p.ID, SessionID: t.SessionID,
			Kind: in.Kind, Text: in.Text, Verdict: in.Verdict, Spot: in.Spot, Files: in.Files, Extra: in.Extra, Artifacts: attached,
			CreatedAt: now}
		if err := s.saveReply(ctx, r, rec, t, rep, now); err != nil {
			return err
		}
		out.ReplyID = rep.ID
		return nil
	})
	return out, err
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

// MarkRead marks a thread read by the owner. It records no event: other
// devices learn of it on their next reload.
func (s *Service) MarkRead(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.store.InTx(ctx, func(r Repo) error {
		t, err := r.GetThreadForUpdate(ctx, owner, id)
		if err != nil {
			return err
		}
		t.MarkRead(s.clock.Now())
		return r.UpdateThread(ctx, t)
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
		if err := t.SetStatus(in.Status, now); err != nil {
			return err
		}
		if err := r.UpdateThread(ctx, t); err != nil {
			return err
		}
		_, err = rec.add(ctx, ownerEvent(owner, eventlogdomain.EventThreadStatus, t, t.ID, now))
		return err
	})
}

func (s *Service) checkReplyBody(ctx context.Context, owner kernel.OwnerID, text string, files []media.FileRef) error {
	if err := checkText("text", text, false, MaxReplyText); err != nil {
		return err
	}
	if len(files) > MaxReplyFiles {
		return kernel.Invalid("at most %d files per reply", MaxReplyFiles)
	}
	for _, f := range files {
		if err := f.Validate(); err != nil {
			return err
		}
	}
	return s.files.Confirm(ctx, owner, withPreviews(files))
}

// saveReply numbers a reply with its event and stores it, giving access to
// the artifacts it attaches.
func (s *Service) saveReply(ctx context.Context, r Repo, rec *recorder, t *Thread, rep *Reply, now time.Time) error {
	seq, err := rec.add(ctx, ownerEvent(rep.Owner, eventlogdomain.EventReplyAdded, t, rep.ID, now))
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
	return s.grantAttached(ctx, r, rec, t, rep)
}

func ownerEvent(owner kernel.OwnerID, kind string, t *Thread, ref string, at time.Time) eventlogdomain.Event {
	return eventlogdomain.Event{Owner: owner, Kind: kind, ThreadID: t.ID, RefID: ref, SessionID: t.SessionID, At: at}
}
