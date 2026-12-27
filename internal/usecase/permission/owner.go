package permission

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Settings returns the access level, how many agent sessions it lets read a
// new canvas, and what agents may edit without asking.
func (s *Service) Settings(ctx context.Context, owner kernel.OwnerID) (AccessSettings, error) {
	l, edit, err := s.store.Choices(ctx, owner)
	if err != nil {
		return AccessSettings{}, err
	}
	canvas := permissiondomain.Artifact{ID: "new", Owner: owner, Author: permissiondomain.AuthorOwner}
	n, err := s.readers(ctx, canvas, l, permissiondomain.Setting{}, nil)
	return AccessSettings{Level: int(l), NewReaders: n, AgentsEdit: string(edit)}, err
}

// SetAgentsEdit changes at once what the owner's agents may edit without
// asking: only what each session made, or each other's work too. Grants,
// and the owner's no to a request to edit, stay as they are.
func (s *Service) SetAgentsEdit(ctx context.Context, owner kernel.OwnerID, choice string) (AccessSettings, error) {
	v, err := permissiondomain.ParseAgentsEdit(choice)
	if err != nil {
		return AccessSettings{}, err
	}
	now := s.clock.Now()
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		if err := r.SetAgentsEdit(ctx, owner, v, now); err != nil {
			return err
		}
		return rec.add(ctx, s.event(owner, eventlogdomain.EventAccessLevel, "", "", now))
	})
	if err == nil {
		err = s.answerCovered(ctx, owner, "")
	}
	if err != nil {
		return AccessSettings{}, err
	}
	return s.Settings(ctx, owner)
}

// SetLevel changes the access level at once. Grants and per-artifact rules
// stay; the answer lists every grant so the app can show what stays readable
// beyond a narrower level. The agents told no may ask again.
func (s *Service) SetLevel(ctx context.Context, owner kernel.OwnerID, n int) (AccessLevelOutput, error) {
	l, err := permissiondomain.ParseLevel(n)
	if err != nil {
		return AccessLevelOutput{}, err
	}
	now := s.clock.Now()
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		if err := r.SetLevel(ctx, owner, l, now); err != nil {
			return err
		}
		if err := r.ForgetDenials(ctx, owner, ""); err != nil {
			return err
		}
		return rec.add(ctx, s.event(owner, eventlogdomain.EventAccessLevel, "", "", now))
	})
	if err == nil {
		err = s.answerCovered(ctx, owner, "")
	}
	if err != nil {
		return AccessLevelOutput{}, err
	}
	grants, err := s.Grants(ctx, owner)
	return AccessLevelOutput{Level: int(l), Grants: grants.Grants}, err
}

// ArtifactAccess is who can read one artifact.
func (s *Service) ArtifactAccess(ctx context.Context, owner kernel.OwnerID, artifactID string) (ArtifactAccess, error) {
	art, err := s.artifacts.Artifact(ctx, owner, artifactID)
	if err != nil {
		return ArtifactAccess{}, err
	}
	set, err := s.store.GetArtifactSetting(ctx, owner, artifactID)
	if err != nil {
		return ArtifactAccess{}, err
	}
	grants, err := s.store.ListGrants(ctx, owner, artifactID)
	if err != nil {
		return ArtifactAccess{}, err
	}
	level, agentsEdit, err := s.store.Choices(ctx, owner)
	if err != nil {
		return ArtifactAccess{}, err
	}
	readers, err := s.readers(ctx, art, level, set, grants)
	if err != nil {
		return ArtifactAccess{}, err
	}
	editors, maker, err := s.editors(ctx, art, permissiondomain.PolicyData{Level: level, AgentsEdit: agentsEdit,
		Settings: []permissiondomain.Setting{set}, Grants: grants})
	if err != nil {
		return ArtifactAccess{}, err
	}
	out := ArtifactAccess{ArtifactID: artifactID, Rule: set.Rule.Kind(), MachineID: set.Rule.MachineID(), Hidden: set.Hidden,
		Grants: wireGrants(grants), Readers: readers, Editors: editors, Maker: maker, Unpublished: art.Unpublished,
		AllAgents: permissiondomain.Readers(art, level, set, nil).All}
	if art.Author == permissiondomain.AuthorAgent {
		out.MadeBy = art.SessionID
	}
	return out, nil
}

// SetArtifactAccess sets one artifact's rule and Hidden flag. The agents
// told no for it may ask to read it again; a no to editing stays.
func (s *Service) SetArtifactAccess(ctx context.Context, owner kernel.OwnerID, artifactID string, in ArtifactAccessInput) error {
	rule, err := permissiondomain.NewRule(in.Rule, in.MachineID)
	if err != nil {
		return err
	}
	art, err := s.artifacts.Artifact(ctx, owner, artifactID)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	if now.UnixMilli() <= art.CreatedAt.UnixMilli() {
		// Owner changes are dated after the artifact's creation, even when
		// the clock has not moved since: a late upload retry can then tell
		// an owner's change from the audience the upload was made with.
		now = time.UnixMilli(art.CreatedAt.UnixMilli() + 1)
	}
	set := permissiondomain.Setting{ArtifactID: artifactID, Rule: rule, Hidden: in.Hidden, UpdatedAt: now}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if m := rule.MachineID(); m != "" {
			if err := checkSubject(ctx, r, owner, permissiondomain.ScopeMachine, m); err != nil {
				return err
			}
		}
		if err := checkArtifact(ctx, r, owner, artifactID); err != nil {
			return err
		}
		if err := r.SaveArtifactSetting(ctx, owner, set); err != nil {
			return err
		}
		if in.Hidden || rule.Kind() == permissiondomain.RuleOwnerOnly {
			members := MemberAccess{Owner: owner, ArtifactID: artifactID}
			if err := members.EndRequests(ctx, r, rec.batch, now); err != nil {
				return err
			}
		}
		if err := r.ForgetDenials(ctx, owner, artifactID); err != nil {
			return err
		}
		return rec.changed(ctx, s.event(owner, eventlogdomain.EventAccessChanged, artifactID, artifactID, now))
	})
	if err != nil {
		return err
	}
	return s.answerCovered(ctx, owner, artifactID)
}

// Grants is every explicit permission, for the review list.
func (s *Service) Grants(ctx context.Context, owner kernel.OwnerID) (GrantList, error) {
	gs, err := s.store.ListGrants(ctx, owner, "")
	return GrantList{Grants: wireGrants(gs)}, err
}

// AddGrant lets a session or a machine read an artifact without a request.
func (s *Service) AddGrant(ctx context.Context, owner kernel.OwnerID, in GrantInput) (GrantOutput, error) {
	g, err := permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: owner, ArtifactID: in.ArtifactID, Scope: in.Scope, SubjectID: in.SubjectID,
		Origin: permissiondomain.OriginDirect, CanEdit: in.CanEdit}, s.clock.Now())
	if err != nil {
		return GrantOutput{}, err
	}
	art, err := s.artifacts.Artifact(ctx, owner, in.ArtifactID)
	if err != nil {
		return GrantOutput{}, err
	}
	if g.CanEdit && !art.Editable {
		return GrantOutput{}, ownerNotEditable()
	}
	id := g.ID
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := checkSubject(ctx, r, owner, g.Scope, g.SubjectID); err != nil {
			return err
		}
		if err := checkArtifact(ctx, r, owner, g.ArtifactID); err != nil {
			return err
		}
		err := r.CreateGrant(ctx, g)
		if kernel.Is(err, kernel.KindConflict) && g.CanEdit {
			// It can read already: the grant it has now also gives editing.
			id, err = s.raise(ctx, r, rec, g)
			return err
		}
		if err != nil {
			return err
		}
		return rec.changed(ctx, s.event(owner, eventlogdomain.EventAccessGranted, g.ArtifactID, g.ID, g.CreatedAt))
	})
	if err == nil {
		err = s.answerCovered(ctx, owner, g.ArtifactID)
	}
	return GrantOutput{GrantID: id}, err
}

// raise gives editing to the grant the session of g already has, and
// returns its id.
func (s *Service) raise(ctx context.Context, r Repo, rec *recorder, g *permissiondomain.Grant) (string, error) {
	has, err := r.GrantFor(ctx, g.Owner, g.ArtifactID, g.Scope, g.SubjectID)
	if err != nil {
		return "", err
	}
	if has.CanEdit {
		return has.ID, nil
	}
	if err := r.SetGrantEdit(ctx, g.Owner, has.ID, true); err != nil {
		return "", err
	}
	return has.ID, rec.changed(ctx, s.event(g.Owner, eventlogdomain.EventAccessChanged, g.ArtifactID, has.ID, g.CreatedAt))
}

// SetGrantEdit switches a session's grant between Can edit and Can view.
// Taking editing away stops the session's next post: it takes the artifact's
// lock, which a post holds while it checks the grant.
func (s *Service) SetGrantEdit(ctx context.Context, owner kernel.OwnerID, id string, in GrantEditInput) error {
	g, err := s.store.GetGrant(ctx, owner, id)
	if err != nil {
		return ownerNotFound(err, "grant", id)
	}
	if in.CanEdit {
		if g.Scope != permissiondomain.ScopeSession {
			return kernel.Invalid("only one agent session can be allowed to edit, not a whole computer").
				WithFix("give that session access of its own, with can_edit")
		}
		art, err := s.artifacts.Artifact(ctx, owner, g.ArtifactID)
		if err != nil {
			return err
		}
		if !art.Editable {
			return ownerNotEditable()
		}
	}
	now := s.clock.Now()
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if in.CanEdit {
			if err := checkSubject(ctx, r, owner, g.Scope, g.SubjectID); err != nil {
				return err
			}
		}
		if err := checkArtifact(ctx, r, owner, g.ArtifactID); err != nil {
			return err
		}
		if err := r.SetGrantEdit(ctx, owner, id, in.CanEdit); err != nil {
			return ownerNotFound(err, "grant", id)
		}
		return rec.changed(ctx, s.event(owner, eventlogdomain.EventAccessChanged, g.ArtifactID, id, now))
	})
	if err != nil {
		return err
	}
	return s.answerCovered(ctx, owner, g.ArtifactID)
}

// lower takes editing from the grant req's session has for its artifact.
func (s *Service) lower(ctx context.Context, r Repo, rec *recorder, req *Request, now time.Time) error {
	has, err := r.GrantFor(ctx, req.Owner, req.ArtifactID, permissiondomain.ScopeSession, req.SessionID)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && !has.CanEdit {
		return nil
	}
	if err != nil {
		return err
	}
	if err := r.SetGrantEdit(ctx, req.Owner, has.ID, false); err != nil {
		return err
	}
	return rec.changed(ctx, s.event(req.Owner, eventlogdomain.EventAccessChanged, req.ArtifactID, has.ID, now))
}

// ownerNotEditable is the owner trying to let an agent edit an upload or a copy.
func ownerNotEditable() error {
	return kernel.Invalid("agents can't edit a file you added or a copy somebody sent you").
		WithFix("they can read it; ask the agent for a new artifact")
}

// RemoveGrant takes a permission away; the agent's next read is checked
// against the level again, and file links it holds run out within minutes.
func (s *Service) RemoveGrant(ctx context.Context, owner kernel.OwnerID, id string) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		g, err := r.GetGrant(ctx, owner, id)
		if err != nil {
			return ownerNotFound(err, "grant", id)
		}
		// The artifact's lock, which a post by that session holds while it
		// checks the grant: the post is in before the removal, or refused.
		if _, err := r.LockArtifact(ctx, owner, g.ArtifactID); err != nil {
			return err
		}
		if err := r.DeleteGrant(ctx, owner, id); err != nil {
			return err
		}
		return rec.changed(ctx, s.event(owner, eventlogdomain.EventAccessRevoked, g.ArtifactID, g.ID, now))
	})
}

// Requests lists the access requests waiting for an answer.
func (s *Service) Requests(ctx context.Context, owner kernel.OwnerID) (AccessRequestList, error) {
	now := s.clock.Now()
	rows, err := s.store.ListOpenRequests(ctx, owner, now)
	if err != nil {
		return AccessRequestList{}, err
	}
	out := AccessRequestList{Requests: make([]AccessRequest, 0, len(rows))}
	for i := range rows {
		out.Requests = append(out.Requests, rows[i].Wire(now, rows[i].DeniedAt))
	}
	return out, nil
}

// DecideRequest answers an access request: allowing makes a grant,
// which stays until the owner removes it; denying may mute the session or
// the machine.
func (s *Service) DecideRequest(ctx context.Context, owner kernel.OwnerID, id, decision string) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		req, err := r.GetRequest(ctx, owner, id)
		if err != nil {
			return ownerNotFound(err, "access request", id)
		}
		out, err := req.Decide(decision, now)
		if err != nil {
			return err
		}
		if err := s.applyOutcome(ctx, r, rec, req, out); err != nil {
			return err
		}
		// req was read before any lock, so another decision or a revoke may
		// have closed it since: UpdateRequest changes only an open request
		// and is a Conflict otherwise, which rolls back the grant or mute
		// above. It stays after applyOutcome's request lock: revoking takes
		// that lock before it closes requests, so taking the request's row
		// first would deadlock with it.
		if err := r.UpdateRequest(ctx, req); err != nil {
			return err
		}
		e := s.event(owner, eventlogdomain.EventAccessDecided, req.ArtifactID, req.ID, now)
		e.SessionID = req.SessionID
		return rec.add(ctx, e)
	})
}

// UndoDecision takes back an answer: the grant the request made goes, and the
// request waits for an answer again, if the session that asked is still there
// to get it. A mute stays; it is removed on its own.
func (s *Service) UndoDecision(ctx context.Context, owner kernel.OwnerID, id string) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		req, err := r.GetRequest(ctx, owner, id)
		if err != nil {
			return ownerNotFound(err, "access request", id)
		}
		live, err := r.SubjectLive(ctx, owner, permissiondomain.ScopeSession, req.SessionID)
		if err != nil {
			return err
		}
		// Keep the usual lock order. Losing the original prevents reopening
		// the request, but must not keep a grant made by this yes.
		_, targetErr := req.lockTarget(ctx, r)
		readGrant := !req.WantsEdit && req.Status == permissiondomain.RequestAllowed
		if targetErr != nil && (!readGrant || !kernel.Is(targetErr, kernel.KindNotFound)) {
			return targetErr
		}
		was, err := req.Reopen(now)
		if err != nil {
			return err
		}
		taken, err := s.takeBack(ctx, r, rec, req, was, now)
		if err != nil {
			return err
		}
		canReopen := live && targetErr == nil
		if taken && !canReopen {
			return nil
		}
		if targetErr != nil {
			return targetErr
		}
		if !live {
			return kernel.Conflict("this request can't be reopened: the agent session that asked has ended")
		}
		if err := r.ReopenRequest(ctx, req, was); err != nil {
			return err
		}
		e := s.event(owner, eventlogdomain.EventAccessRequested, req.ArtifactID, req.ID, now)
		e.SessionID = req.SessionID
		return rec.add(ctx, e)
	})
}

// takeBack removes what the answer to req gave, and reports whether there
// was anything: the grants the request made, or the editing it added to a
// grant the session already had.
func (s *Service) takeBack(ctx context.Context, r Repo, rec *recorder, req *Request, was string, now time.Time) (bool, error) {
	grants, err := r.ListGrants(ctx, req.Owner, req.ArtifactID)
	if err != nil {
		return false, err
	}
	taken := false
	for _, g := range grants {
		if g.RequestID != req.ID {
			continue
		}
		taken = true
		if err := r.DeleteGrant(ctx, req.Owner, g.ID); err != nil {
			return false, err
		}
		if err := rec.changed(ctx, s.event(req.Owner, eventlogdomain.EventAccessRevoked, g.ArtifactID, g.ID, now)); err != nil {
			return false, err
		}
	}
	if req.WantsEdit && was == permissiondomain.RequestAllowed && !taken {
		return true, s.lower(ctx, r, rec, req, now)
	}
	return taken, nil
}

// applyOutcome stores the grant or mute a decision made. A grant the agent
// already has (from an earlier yes for its machine) is kept as it is.
func (s *Service) applyOutcome(ctx context.Context, r Repo, rec *recorder, req *Request, out Outcome) error {
	if out.Mute != nil {
		return r.CreateMute(ctx, out.Mute)
	}
	if out.Grant == nil {
		return nil
	}
	// No grant for a session revoked, or a machine removed, since it asked.
	if err := checkSubject(ctx, r, out.Grant.Owner, out.Grant.Scope, out.Grant.SubjectID); err != nil {
		return err
	}
	if _, err := req.lockTarget(ctx, r); err != nil {
		return err
	}
	err := r.CreateGrant(ctx, out.Grant)
	if kernel.Is(err, kernel.KindConflict) {
		if out.Grant.CanEdit {
			_, err := s.raise(ctx, r, rec, out.Grant)
			return err
		}
		return nil
	}
	if err != nil {
		return err
	}
	g := out.Grant
	return rec.changed(ctx, s.event(g.Owner, eventlogdomain.EventAccessGranted, g.ArtifactID, g.ID, g.CreatedAt))
}

// checkArtifact returns a NotFound error if the artifact was deleted, under
// its row lock, so what the transaction writes next can't outlive a delete
// that raced it.
func checkArtifact(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID string) error {
	deleted, err := r.LockArtifact(ctx, owner, artifactID)
	if err != nil {
		return err
	}
	if deleted {
		return NotFound(artifactID)
	}
	return nil
}

// checkSubject returns a NotFound error unless the session or machine a
// grant or rule names is live. It reads through the transaction's repo r,
// under the machine's request lock that revoking a session and removing a
// machine also take: the grant written next in the same transaction never
// names one that ended, and nothing waits on a connection the transaction
// holds (SQLite in memory has only one).
func checkSubject(ctx context.Context, r Repo, owner kernel.OwnerID, scope, id string) error {
	live, err := r.SubjectLive(ctx, owner, scope, id)
	switch {
	case err != nil:
		return err
	case live:
		return nil
	case scope == permissiondomain.ScopeSession:
		return kernel.NotFound("session %s not found", id).WithFix("pick a live session from the sessions list")
	default:
		return kernel.NotFound("machine %s not found", id).WithFix("pick a machine from the machines list")
	}
}
