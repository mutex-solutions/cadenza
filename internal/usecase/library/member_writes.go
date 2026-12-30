package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// holdMemberAgent is only for comments and text saves. Keep holdFor closed
// to sessions: no other change by a person is open to their agent. Remove
// and the member's switch take these same locks before changing access.
func (s *Service) holdMemberAgent(ctx context.Context, r Repo, x Reach, maker *Thread) (held, error) {
	if !x.Agent() || x.role != librarydomain.RoleEdit {
		return held{}, permission.NotFound(x.id)
	}
	if err := LockBoth(ctx, r, x.owner, x.caller); err != nil {
		return held{}, err
	}
	// Two computers of two accounts, the agent's and then the maker's: who
	// takes both has both accounts, so no two do it at once, and an end of
	// the session takes no lock of the maker's.
	if err := holdSession(ctx, r, Actor{Owner: x.caller, SessionID: x.session}, false); err != nil {
		return held{}, err
	}
	w, err := hold(ctx, r, x.owner, holding{id: x.id, maker: maker})
	if err != nil {
		return held{}, err
	}
	o, d, err := s.agentOriginal(ctx, r, Caller{Account: x.caller, SessionID: x.session}, x.id)
	if err != nil {
		return held{}, err
	}
	if d != permissiondomain.Read || o.Owner != x.owner {
		return held{}, permission.NotFound(x.id)
	}
	if o.Role != librarydomain.RoleEdit {
		return held{}, viewOnly(o.Role, librarydomain.RoleEdit, x.id)
	}
	session, err := r.GetAgentSession(ctx, x.caller, x.session)
	if err != nil {
		return held{}, err
	}
	w.by, w.ownerRead, w.authorAgent = x, w.t.ReadAt, accessdomain.AgentLabel(session.Agent)
	return w, nil
}

// SharedComment writes plain text only, on shared work or on a note of the
// session's own person. Never accept a target session, a verdict, attachments
// or an invitation from an agent.
func (s *Service) SharedComment(ctx context.Context, x Reach, text string) (string, error) {
	if err := checkText("text", text, true, MaxReplyText); err != nil {
		return "", err
	}
	if x.Agent() && x.Owned() {
		return s.commentOnOwnNote(ctx, x, text)
	}
	var id string
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		w, err := s.holdMemberAgent(ctx, r, x, nil)
		if err != nil {
			return err
		}
		p, err := r.LatestPost(ctx, x.owner, x.id)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		to, err := recipient(ctx, r, w.t, now, p.SessionID, "")
		if err != nil {
			return err
		}
		id = kernel.NewID("r")
		rep := &Reply{ID: id, Owner: x.owner, ThreadID: x.id, PostID: p.ID, SessionID: to,
			Kind: librarydomain.ReplyNote, Text: text, CreatedAt: now, Author: x.caller, AuthorAgent: w.authorAgent}
		if err := s.saveReply(ctx, rec, w, rep, nil, 0); err != nil {
			return err
		}
		return w.wrote(ctx, r, now)
	})
	return id, err
}

// SharedNoteSave retains the pictures already on the note. The caller
// supplies no file references and cannot revive files of an older version.
func (s *Service) SharedNoteSave(ctx context.Context, x Reach, base int, body string) (NoteSaved, error) {
	if x.Agent() && x.Owned() {
		return s.saveOwnNote(ctx, x, base, body)
	}
	if !x.Agent() || x.role != librarydomain.RoleEdit {
		return NoteSaved{}, permission.NotFound(x.id)
	}
	p, err := s.store.LatestPost(ctx, x.owner, x.id)
	if err != nil {
		return NoteSaved{}, err
	}
	return s.saveNote(ctx, x, NoteSave{BaseVersion: base, Body: body, Files: attachedFiles(*p)})
}

func (s *Service) holdSave(ctx context.Context, r Repo, x Reach, maker *Thread) (held, error) {
	if x.Agent() {
		return s.holdMemberAgent(ctx, r, x, maker)
	}
	if !x.Owned() {
		return holdFor(ctx, r, x, holding{id: x.id, maker: maker})
	}
	return holdToPutBack(ctx, r, x)
}
