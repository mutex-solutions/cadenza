package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// MaxReplyArtifacts is how many of the owner's artifacts one reply may attach.
const MaxReplyArtifacts = 10

// Attaching one of the owner's artifacts to a reply gives the agents on the
// thread's machine access to it (R16): a grant with origin reply, which the
// app shows as "shared with <agent> on <machine>" and the owner can remove.
// The machine, not the session, as with Allow: sessions restart often, and
// R16 names the machine. The grant is made in the reply's transaction, so
// the agent never gets a reply naming an artifact it cannot open.

// attachedIDs checks the artifacts a reply attaches, before any
// transaction: at most MaxReplyArtifacts, each named once.
func attachedIDs(ids []string) ([]string, error) {
	if len(ids) > MaxReplyArtifacts {
		return nil, kernel.Invalid("at most %d artifacts per reply, got %d", MaxReplyArtifacts, len(ids))
	}
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		if id == "" {
			return nil, kernel.Invalid("an attached artifact needs its id")
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

// grantAttached gives the agents on t's machine access to each artifact rep
// attaches. An agent that already has the same grant keeps it as it is.
func (s *Service) grantAttached(ctx context.Context, r Repo, rec *recorder, t *Thread, rep *Reply) error {
	if len(rep.Artifacts) == 0 {
		return nil
	}
	if t.OwnerMade() || t.MachineID == "" {
		return kernel.Invalid("%s is yours, so there is no agent to share with", t.ID).
			WithFix("attach artifacts to a reply on an agent's work")
	}
	live, err := r.SubjectLive(ctx, rep.Owner, permissiondomain.ScopeMachine, t.MachineID)
	if err != nil {
		return err
	}
	if !live {
		return kernel.Conflict("the machine of %s was removed, so there is no agent to share with", t.ID).
			WithFix("send the reply without attached artifacts")
	}
	for _, id := range rep.Artifacts {
		a, err := s.attachable(ctx, r, rep.Owner, id)
		if err != nil {
			return err
		}
		if err := s.grantForReply(ctx, r, rec, a, rep, t.MachineID); err != nil {
			return err
		}
	}
	return nil
}

// attachable loads one of the owner's artifacts to attach, under its row
// lock: published uploads and canvases only, each refusal saying why.
func (s *Service) attachable(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*Thread, error) {
	a, err := r.GetThreadForUpdate(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		gone, err := r.WasDeleted(ctx, owner, id)
		if err != nil {
			return nil, err
		}
		if gone {
			return nil, kernel.Conflict("%s was deleted, so it can't be attached", id).WithFix("attach another of your uploads or canvases")
		}
		return nil, kernel.NotFound("artifact %s not found", id).WithFix("attach one of your uploads or canvases")
	}
	if err != nil {
		return nil, err
	}
	if !a.OwnerMade() {
		return nil, kernel.Invalid("%s is an agent's work; only your uploads and canvases can be attached", id)
	}
	if a.Unpublished {
		return nil, kernel.Conflict("%s is unpublished, so no agent could read it", id).WithFix("publish it again, then attach it")
	}
	return a, nil
}

// grantForReply stores one grant from reply rep, for the agents on
// machineID to read artifact a, and its event.
func (s *Service) grantForReply(ctx context.Context, r Repo, rec *recorder, a *Thread, rep *Reply, machineID string) error {
	now := rep.CreatedAt
	g, err := permission.NewGrant(permission.GrantSpec{Owner: a.Owner, ArtifactID: a.ID, Scope: permissiondomain.ScopeMachine,
		SubjectID: machineID, Origin: permissiondomain.OriginReply, ReplyID: rep.ID}, now)
	if err != nil {
		return err
	}
	err = r.CreateGrant(ctx, g)
	if kernel.Is(err, kernel.KindConflict) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = rec.add(ctx, ownerEvent(a.Owner, eventlogdomain.EventAccessGranted, a, g.ID, now))
	return err
}
