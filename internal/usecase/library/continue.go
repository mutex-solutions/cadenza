package library

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// maxAgentThreads is how many of the session's own artifacts it lists.
const maxAgentThreads = 100

// AgentReply lets the agent answer one of the owner's comments.
func (s *Service) AgentReply(ctx context.Context, a Actor, replyID, text string) error {
	if err := checkText("text", text, true, MaxReplyText); err != nil {
		return err
	}
	now := s.clock.Now()
	return s.checked(ctx, a, func(g *gate) error {
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			if err := holdSession(ctx, r, a, false); err != nil {
				return err
			}
			return s.agentReplyIn(ctx, r, rec, a, g, replyText{replyID, text, now})
		})
	})
}

// replyText is an agent's answer to one of the owner's comments.
type replyText struct {
	replyID, text string
	at            time.Time
}

func (s *Service) agentReplyIn(ctx context.Context, r Repo, rec *recorder, a Actor, g *gate, in replyText) error {
	rep, err := r.GetReply(ctx, a.Owner, in.replyID)
	if err := s.inThread(ctx, r, a, g, named{what: "reply", id: in.replyID, threadID: rep.threadOf(), loadErr: err, action: "a reply", lock: true}); err != nil {
		return err
	}
	if rep.Kind == librarydomain.ReplyAnswer {
		return kernel.Invalid("reply %s is an answer to your question", in.replyID).WithFix("answer comments and notes only")
	}
	// Another reply may have landed while we waited for the thread lock.
	rep, err = r.GetReply(ctx, a.Owner, in.replyID)
	if err != nil {
		return orTakenBack(err, in.replyID)
	}
	if rep.AgentReply == in.text {
		return nil
	}
	if err := agentMentions(ctx, r, rep, a, in); err != nil {
		return err
	}
	if err := r.SetAgentReply(ctx, a.Owner, rep.ID, in.text, in.at); err != nil {
		return orTakenBack(err, rep.ID)
	}
	if _, err = rec.add(ctx, s.event(a, eventlogdomain.EventAgentReplied, rep.ThreadID, rep.ID, in.at)); err != nil {
		return err
	}
	return rec.trace(ctx, TraceLine{Owner: a.Owner, ArtifactID: rep.ThreadID, By: byAgent(a), Action: librarydomain.TraceReplied,
		SubjectKind: librarydomain.SubjectReply, SubjectID: rep.ID, At: in.at})
}

// Done marks a thread ready for review. An empty id or LatestThread means
// the session's most recent open thread.
// It returns which one it marked: without an id the agent can't know.
func (s *Service) Done(ctx context.Context, a Actor, threadID, summary string) (DoneOutput, error) {
	if err := checkText("summary", summary, false, MaxSummary); err != nil {
		return DoneOutput{}, err
	}
	now := s.clock.Now()
	var out DoneOutput
	err := s.checked(ctx, a, func(g *gate) error {
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			if err := holdSession(ctx, r, a, false); err != nil {
				return err
			}
			t, err := s.doneThread(ctx, r, a, g, threadID)
			if err != nil {
				return err
			}
			t.Summary = summary
			if err := t.MarkReady(now); err != nil {
				return err
			}
			if err := r.UpdateThread(ctx, t); err != nil {
				return err
			}
			out = DoneOutput{OK: true, ThreadID: t.ID, Title: t.Title}
			if out.OpenQuestions, out.NextStep, err = stillAsked(ctx, r, a, t); err != nil {
				return err
			}
			if _, err = rec.add(ctx, s.event(a, eventlogdomain.EventThreadReady, t.ID, t.ID, now)); err != nil {
				return err
			}
			return rec.trace(ctx, t.did(byAgent(a), librarydomain.TraceReady, now))
		})
	})
	return out, err
}

// stillAsked is how many questions the session asked on t are open, and what
// the agent does about them: after done it may stop, and then nobody would
// wait for the answers.
func stillAsked(ctx context.Context, r Repo, a Actor, t *Thread) (int, string, error) {
	if t.OpenQuestions == 0 {
		return 0, "", nil
	}
	qs, err := r.ListQuestions(ctx, a.Owner, t.ID)
	if err != nil {
		return 0, "", err
	}
	open, ids := 0, []string{}
	for _, q := range qs {
		if q.Status != librarydomain.QuestionOpen || q.SessionID != a.SessionID {
			continue
		}
		open++
		// Wait and withdraw take the questions of a post by its id, but a
		// review, and a question that came without a post, only by its own.
		id := q.PostID
		if q.Review || id == "" {
			id = q.ID
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if open == 0 {
		return 0, "", nil
	}
	said := "1 question still waits for your human"
	if open > 1 {
		said = fmt.Sprintf("%d questions still wait for your human", open)
	}
	latest := ids[len(ids)-1]
	step := said + ": run `cadenza wait " + latest + "` for the answers, or take them back with `cadenza withdraw " + latest + "`"
	if len(ids) > 1 {
		step += "; the same for " + strings.Join(ids[:len(ids)-1], ", ")
	}
	return open, step, nil
}

// doneThread is the thread `cadenza done` names: the session's latest open
// thread, or one it may continue, under its row lock: done writes the whole
// row back.
func (s *Service) doneThread(ctx context.Context, r Repo, a Actor, g *gate, threadID string) (*Thread, error) {
	if threadID == "" || threadID == LatestThread {
		t, err := latestOpenForUpdate(ctx, r, a)
		if kernel.Is(err, kernel.KindNotFound) {
			return nil, kernel.NotFound("this session has no open artifact").WithFix("pass the artifact's id; see `cadenza artifacts`")
		}
		return t, err
	}
	t, err := getThreadForUpdate(ctx, r, a, threadID)
	if err != nil {
		return nil, err
	}
	h, err := mayWrite(g, a, t, threadID)
	if err != nil {
		return nil, err
	}
	if err := onlyVersions(h, t, "finished work"); err != nil {
		return nil, err
	}
	return t, stillEditable(ctx, r, a, h, t)
}

// AgentThreads lists the open threads the agent may continue: its session's
// own, and those a grant lets it edit, newest first. Threads it can only read
// are in `artifacts`. Neither other sessions' work nor what is hidden is read,
// and the policy decides only what isn't the session's own.
func (s *Service) AgentThreads(ctx context.Context, a Actor) (ThreadList, error) {
	rows, err := s.store.Continuable(ctx, a.viewer(), maxAgentThreads+1)
	if err != nil {
		return ThreadList{}, err
	}
	var others []string
	for i := range rows {
		if !rows[i].owns(a) {
			others = append(others, rows[i].ID)
		}
	}
	if len(others) > 0 {
		p, err := s.policy(ctx, a, others...)
		if err != nil {
			return ThreadList{}, err
		}
		rows = slices.DeleteFunc(rows, func(r ThreadRow) bool { return !r.owns(a) && !p.MayEdit(r.Artifact()) })
	}
	// Storage limits only the session's own work. Remove its lookahead
	// without dropping edit grants interleaved anywhere in the list.
	own := 0
	next := ""
	for i := range rows {
		if rows[i].owns(a) {
			own++
		}
		if own > maxAgentThreads {
			rows = slices.Delete(rows, i, i+1)
			next = fmt.Sprintf("this is only the first part of this session's work, the %d that changed last; open an older one by its id", maxAgentThreads)
			break
		}
	}
	return ThreadList{Threads: toList(rows).Threads, Next: next}, nil
}
