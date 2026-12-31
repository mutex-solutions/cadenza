package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// An agent that may edit its human's own note saves its text and comments on it
// with the calls that work on a shared one (SharedNoteSave, SharedComment).
// Whether it may is the rule for a post to the note, asked again under its lock.

// ownNote is Resolve for a session that writes to a note of its own account.
// What it may not edit is missing for it.
func (s *Service) ownNote(ctx context.Context, c Caller, id string) (Reach, error) {
	if c.Account == "" || id == "" || len(id) > kernel.MaxIDBytes {
		return Reach{}, permission.NotFound(id)
	}
	a := Actor{Owner: c.Account, SessionID: c.SessionID, MachineID: c.MachineID, MachineName: c.MachineName, Agent: c.Agent}
	t, err := getThread(ctx, s.store, a, id)
	if err != nil {
		return Reach{}, err
	}
	// Loaded for a missing one too, so it costs what a hidden one does.
	p, err := s.policy(ctx, a, id)
	if err != nil {
		return Reach{}, err
	}
	if t == nil || !p.MayEdit(t.Artifact()) {
		return Reach{}, permission.NotFound(id)
	}
	if !t.isNote() {
		return Reach{}, notANote(t)
	}
	return Reach{owner: c.Account, caller: c.Account, session: c.SessionID, id: id, agent: a,
		role: librarydomain.RoleOwner, least: librarydomain.RoleEdit}, nil
}

// notANote tells a session that may edit t why it can't comment or save there.
func notANote(t *Thread) error {
	if !t.Open() {
		return archivedThread(t.ID)
	}
	err := kernel.Forbidden("artifact %s is not a note; comment and note-save work on notes and on work other people shared", t.ID)
	if t.Kind == librarydomain.KindDrawing {
		return err.WithFix("change it with `cadenza draw`")
	}
	return err.WithFix("add a version with `cadenza post --artifact %s`", t.ID)
}

// placeOwnNote holds the session, locks the note x reaches and asks again whether the session may
// edit it. When it may not any more, the note is missing, as in ownNote.
func (s *Service) placeOwnNote(ctx context.Context, r Repo, x Reach, g *gate) (placed, error) {
	to, err := s.postThread(ctx, r, x.agent, target{id: x.id, gate: g})
	if kernel.Is(err, kernel.KindForbidden) {
		return placed{}, permission.NotFound(x.id)
	}
	return to, err
}

// saveOwnNote adds a version with this text. As on a shared note it must be made
// from the latest version, the pictures stay, and a save of just what the latest
// version holds answers with that version.
func (s *Service) saveOwnNote(ctx context.Context, x Reach, base int, body string) (NoteSaved, error) {
	if err := (NoteSave{BaseVersion: base, Body: body}).check(); err != nil {
		return NoteSaved{}, err
	}
	a := x.agent
	var out NoteSaved
	err := s.checked(ctx, a, func(g *gate) error {
		id := kernel.NewID("p")
		pl := postPlan{in: ShowInput{ThreadID: x.id, BaseVersion: base}, target: target{id: x.id, gate: g},
			post: &Post{ID: id, Owner: x.owner, SessionID: a.SessionID, ByAgent: a.Agent, ByMachine: a.MachineName, RetryID: "note-" + id,
				BaseSeq: base, Summary: body, CreatedAt: s.clock.Now(), draftSeq: noMentions}}
		if err := s.prepareEdit(ctx, a, &pl); err != nil {
			return err
		}
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			to, err := s.placeOwnNote(ctx, r, x, g)
			if err != nil {
				return err
			}
			latest, err := latestPost(ctx, r, to.t)
			if err != nil {
				return err
			}
			if latest != nil && latest.Summary == body {
				out = NoteSaved{ArtifactID: x.id, PostID: latest.ID, Version: latest.Seq}
				return nil
			}
			if err := s.ownNoteStale(ctx, r, to.t, base); err != nil {
				return err
			}
			pl.in.Title = to.t.Title
			saved, err := s.postTo(ctx, r, rec, a, to, pl)
			out = NoteSaved{ArtifactID: x.id, PostID: saved.PostID, Version: saved.Version}
			return err
		})
	})
	return out, err
}

// ownNoteStale refuses a save that would cover words the agent has not seen: a
// version after base, or text of the owner that is no version yet.
func (s *Service) ownNoteStale(ctx context.Context, r Repo, t *Thread, base int) error {
	d, err := dirtyDraft(ctx, r, t.Owner, t.ID)
	if err != nil {
		return err
	}
	const again = "run `cadenza open %s`, bring your changes into its text, then save with its version"
	if d != nil {
		return kernel.Conflict("your human is writing in this note now, so nothing was saved").WithReason(kernel.ReasonWriting).
			WithFix("try again in a minute: "+again, t.ID).WithArtifact(t.ID)
	}
	latest := t.Version()
	if base == latest {
		return nil
	}
	who, err := madeBy(ctx, r, t, latest)
	if err != nil {
		return err
	}
	return kernel.Conflict("the note is at version %d, made by %s, not at %d, so nothing was saved", latest, who, base).
		WithReason(kernel.ReasonStale).WithFix(again, t.ID).WithArtifact(t.ID)
}

// commentOnOwnNote stores a comment under the agent's name. It goes to no agent:
// one would take it for the owner's word.
func (s *Service) commentOnOwnNote(ctx context.Context, x Reach, text string) (string, error) {
	var id string
	err := s.checked(ctx, x.agent, func(g *gate) error {
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			to, err := s.placeOwnNote(ctx, r, x, g)
			if err != nil {
				return err
			}
			p, err := r.LatestPost(ctx, x.owner, x.id)
			if err != nil {
				return err
			}
			now := s.clock.Now()
			id = kernel.NewID("r")
			rep := &Reply{ID: id, Owner: x.owner, ThreadID: x.id, PostID: p.ID, Kind: librarydomain.ReplyNote, Text: text,
				CreatedAt: now, AuthorAgent: accessdomain.AgentLabel(x.agent.Agent)}
			w := held{t: to.t, by: x, ownerRead: to.t.ReadAt}
			if err := s.saveReply(ctx, rec, w, rep, nil, 0); err != nil {
				return err
			}
			return w.wrote(ctx, r, now)
		})
	})
	return id, err
}
