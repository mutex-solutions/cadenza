package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/permission"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// LatestThread stands for the session's most recent open thread.
const LatestThread = spec.LatestThread

// maxAgentThreads is how many threads `cadenza threads` lists.
const maxAgentThreads = 100

// AgentReply lets the agent answer one of the owner's comments.
func (s *Service) AgentReply(ctx context.Context, a Actor, replyID, text string) error {
	if err := checkText("text", text, true, MaxReplyText); err != nil {
		return err
	}
	now := s.clock.Now()
	return s.checked(ctx, a, "", func(g *gate) error {
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			return s.agentReplyIn(ctx, r, rec, a, g, replyText{replyID, text, now})
		})
	})
}

// replyText is an agent's answer to one of the owner's comments.
type replyText struct {
	replyID, text string
	at            time.Time
}

// agentReplyIn stores the agent's answer inside the transaction.
func (s *Service) agentReplyIn(ctx context.Context, r Repo, rec *recorder, a Actor, g *gate, in replyText) error {
	rep, err := r.GetReply(ctx, a.Owner, in.replyID)
	if err := s.inThread(ctx, r, a, g, named{what: "reply", id: in.replyID, threadID: rep.threadOf(), loadErr: err}); err != nil {
		return err
	}
	if rep.Kind == spec.ReplyAnswer {
		return kernel.Invalid("reply %s is an answer to your question", in.replyID).WithFix("answer comments and notes only")
	}
	rep.AgentReply, rep.AgentReplyAt = in.text, &in.at
	if err := r.UpdateReply(ctx, rep); err != nil {
		return err
	}
	_, err = rec.add(ctx, s.event(a, spec.EventAgentReplied, rep.ThreadID, rep.ID, in.at))
	return err
}

// Done marks a thread ready for review. An empty id or LatestThread means
// the session's most recent open thread.
func (s *Service) Done(ctx context.Context, a Actor, threadID, summary string) error {
	if err := checkText("summary", summary, false, MaxSummary); err != nil {
		return err
	}
	now := s.clock.Now()
	return s.checked(ctx, a, threadID, func(g *gate) error {
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			t, err := s.doneThread(ctx, r, a, g, threadID)
			if err != nil {
				return err
			}
			if err := t.MarkReady(now); err != nil {
				return err
			}
			if err := r.UpdateThread(ctx, t); err != nil {
				return err
			}
			_, err = rec.add(ctx, s.event(a, spec.EventThreadReady, t.ID, t.ID, now))
			return err
		})
	})
}

// doneThread is the thread `cadenza done` names: the session's latest open
// thread, or one it may continue.
func (s *Service) doneThread(ctx context.Context, r Repo, a Actor, g *gate, threadID string) (*Thread, error) {
	if threadID == "" || threadID == LatestThread {
		t, err := r.LatestOpenThread(ctx, a.Owner, a.SessionID)
		if kernel.Is(err, kernel.KindNotFound) {
			return nil, kernel.NotFound("this session has no open thread").WithFix("pass --thread <id>; see `cadenza threads`")
		}
		return t, err
	}
	t, err := getThread(ctx, r, a, threadID)
	if err != nil {
		return nil, err
	}
	return t, continuable(g, a, t, threadID)
}

// AgentThreads lists the open threads the agent may continue: its own, and
// its agent's threads on the machine whose session ended or went idle (to
// pick up after /clear). Threads it can only read are in `artifacts`.
func (s *Service) AgentThreads(ctx context.Context, a Actor) (spec.ThreadList, error) {
	rows, err := s.store.ListThreads(ctx, a.Owner, a.MachineID, false, maxAgentThreads)
	if err != nil {
		return spec.ThreadList{}, err
	}
	now := s.clock.Now()
	var p *permission.Policy // loaded once a row is another session's
	kept := rows[:0]
	for i := range rows {
		t := &rows[i].Thread
		if !t.ContinuableBy(a, rows[i].Holder, now) {
			continue
		}
		if !t.owns(a) {
			if p == nil {
				if p, err = s.policy(ctx, a, ""); err != nil {
					return spec.ThreadList{}, err
				}
			}
			if !p.Adoptable(t.Artifact()) {
				continue
			}
		}
		kept = append(kept, rows[i])
	}
	return toList(kept), nil
}
