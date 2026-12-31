package library

import (
	"cmp"
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// AgentOriginal is a published artifact opened to the session's person.
// It has no details of the owner's machine or session.
type AgentOriginal struct {
	ThreadRow
	Role, Handle string
}

func (a Actor) caller() Caller { return Caller{Account: a.Owner, SessionID: a.SessionID} }

// ReadAs uses only the member's level and grants, never the maker's.
func (o AgentOriginal) ReadAs(person kernel.OwnerID) permissiondomain.Artifact {
	return permissiondomain.Artifact{ID: o.ID, Owner: person, Author: permissiondomain.AuthorOwner, Shared: true}
}

func (o AgentOriginal) entry(d permissiondomain.Decision) ArtifactEntry {
	e := entry(o.ThreadRow, d)
	e.SharedBy = o.Handle
	e.Notice = "From @" + o.Handle + ", not your human. No task."
	return e
}

// withOriginals is the agent's list with the work of others among it. One
// policy decides all, bound to the live session as on open. more says that
// rows are not all of the person's own.
func (s *Service) withOriginals(ctx context.Context, a Actor, rows []ThreadRow, more bool) (ArtifactList, error) {
	originals, err := s.store.AgentOriginals(ctx, a.Owner, "", maxListed+1)
	if err != nil {
		return ArtifactList{}, err
	}
	originals, moreShared := firstPart(originals, maxListed)
	ids := rowIDs(rows)
	for _, o := range originals {
		ids = append(ids, o.ID)
	}
	p, err := s.store.SessionPolicies(ctx, a.Owner, a.SessionID, ids, liveSince(s.clock.Now()))
	if err != nil {
		return ArtifactList{}, err
	}
	out := listed(p, rows)
	for _, o := range originals {
		if d := p.Decide(o.ReadAs(a.Owner)); d != permissiondomain.Unseen {
			out.Artifacts = append(out.Artifacts, o.entry(d))
		}
	}
	slices.SortStableFunc(out.Artifacts, func(a, b ArtifactEntry) int {
		return cmp.Or(cmp.Compare(b.UpdatedAt, a.UpdatedAt), cmp.Compare(b.ID, a.ID))
	})
	shown, cut := firstPart(out.Artifacts, maxListed)
	if out.Artifacts = shown; more || moreShared || cut {
		out.Next = firstPartNext(maxListed)
	}
	return out, nil
}

// agentOriginal is the single check for a session opening, asking for or
// fetching a file of somebody else's work. Only Resolve gives out a Reach.
func (s *Service) agentOriginal(ctx context.Context, r Repo, c Caller, id string) (AgentOriginal, permissiondomain.Decision, error) {
	if c.SessionID == "" || c.Account == "" || id == "" || len(id) > kernel.MaxIDBytes {
		return AgentOriginal{}, permissiondomain.Unseen, nil
	}
	rows, err := r.AgentOriginals(ctx, c.Account, id, 1)
	if err != nil || len(rows) == 0 {
		return AgentOriginal{}, permissiondomain.Unseen, err
	}
	return s.decideOriginal(ctx, r, c, rows[0])
}

// agentOriginalTo is agentOriginal for a call that needs the role least. One
// that writes is refused with the reason on the session's own work, which the
// same statement finds.
func (s *Service) agentOriginalTo(ctx context.Context, c Caller, id, least string) (AgentOriginal, permissiondomain.Decision, error) {
	if least != librarydomain.RoleEdit || c.SessionID == "" || c.Account == "" || id == "" || len(id) > kernel.MaxIDBytes {
		return s.agentOriginal(ctx, s.store, c, id)
	}
	rows, err := s.store.AgentOriginalOrOwn(ctx, c.Account, c.SessionID, id)
	if err != nil || len(rows) == 0 {
		return AgentOriginal{}, permissiondomain.Unseen, err
	}
	if rows[0].Role == librarydomain.RoleOwner {
		return AgentOriginal{}, permissiondomain.Unseen, ownWork(&rows[0].Thread)
	}
	return s.decideOriginal(ctx, s.store, c, rows[0])
}

func (s *Service) decideOriginal(ctx context.Context, r Repo, c Caller, o AgentOriginal) (AgentOriginal, permissiondomain.Decision, error) {
	p, err := r.SessionPolicy(ctx, c.Account, c.SessionID, o.ID, liveSince(s.clock.Now()))
	if err != nil {
		return AgentOriginal{}, permissiondomain.Unseen, err
	}
	return o, p.Decide(o.ReadAs(c.Account)), nil
}

// noVersions is why a session adds no version to an artifact its person was
// let into, and what it can do instead. err stands when the session doesn't
// see the artifact: then it reads like one that is missing.
func (s *Service) noVersions(ctx context.Context, a Actor, id string, err error) error {
	if !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	o, d, lookup := s.agentOriginal(ctx, s.store, a.caller(), id)
	if lookup != nil {
		return lookup
	}
	if d == permissiondomain.Unseen {
		return err
	}
	refused := kernel.Forbidden("artifact %s belongs to @%s, so agents can't add versions to it", id, o.Handle)
	switch {
	case d != permissiondomain.Read:
		return refused.WithFix("run `cadenza open %s --reason \"…\"` to ask your human to read it", id)
	case o.Role != librarydomain.RoleEdit:
		return refused.WithFix("put your changes in an artifact of your own")
	case o.isNote():
		return refused.WithFix("use `cadenza note-save` to save its text")
	}
	return refused.WithFix("use `cadenza comment` to say what to change, or put your changes in an artifact of your own")
}

// Lock the original before checking membership and reading versions, so a
// change to either can't slip between the two.
func (s *Service) originalPosts(ctx context.Context, r Repo, c Caller, owner kernel.OwnerID, id string) (AgentOriginal, []Post, error) {
	if _, err := r.GetThreadForUpdate(ctx, owner, id); err != nil {
		return AgentOriginal{}, nil, err
	}
	o, d, err := s.agentOriginal(ctx, r, c, id)
	if err != nil {
		return AgentOriginal{}, nil, err
	}
	if d == permissiondomain.Unseen || o.Owner != owner {
		return AgentOriginal{}, nil, permission.NotFound(id)
	}
	if d != permissiondomain.Read {
		return AgentOriginal{}, nil, permission.NotReadable(id)
	}
	posts, err := r.ListPosts(ctx, owner, id)
	return o, posts, err
}

func (s *Service) readOriginal(ctx context.Context, a Actor, id string) (ArtifactContent, error) {
	// Take the artifact lock before resolving again: a removal and a later
	// version must never come between the permission check and the trace.
	owner, _, err := s.store.SharedReach(ctx, a.Owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return ArtifactContent{}, permission.NotFound(id)
	}
	if err != nil {
		return ArtifactContent{}, err
	}
	var o AgentOriginal
	var posts []Post
	err = s.store.InTx(ctx, func(r Repo) error {
		o, posts, err = s.originalPosts(ctx, r, a.caller(), owner, id)
		if err != nil {
			return err
		}
		line := o.did(byAgent(a), librarydomain.TraceOpened, s.clock.Now())
		line.Version = latestVersion(posts)
		return WriteTrace(ctx, r, line)
	})
	if err != nil {
		return ArtifactContent{}, err
	}
	s.renewNotes(ctx, &o.Thread, posts)
	// Never keep a draft or send decisions when reading another person's work.
	views, err := s.publishedViews(ctx, a.Owner, &o.Thread, posts)
	if err != nil {
		return ArtifactContent{}, err
	}
	if err := viewerPosts(views); err != nil {
		return ArtifactContent{}, err
	}
	out := ArtifactContent{Artifact: o.entry(permissiondomain.Read), Version: latestVersion(posts), Posts: views}
	out.Artifact.Version = out.Version
	if o.isNote() {
		can := o.Role == librarydomain.RoleEdit
		out.CanSaveNote = &can
	}
	return out, nil
}

func (s *Service) agentOriginalFile(ctx context.Context, x Reach, hash, name string) (files.FileURL, error) {
	err := s.store.InTx(ctx, func(r Repo) error {
		o, posts, err := s.originalPosts(ctx, r, Caller{Account: x.caller, SessionID: x.session}, x.owner, x.id)
		if kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindForbidden) {
			return kernel.NotFound("file not found")
		}
		if err != nil {
			return err
		}
		for _, post := range published(o.Thread, posts) {
			for _, ref := range postFiles(post) {
				if ref.HasHash(hash) {
					return nil
				}
			}
		}
		return kernel.NotFound("file not found")
	})
	if err != nil {
		return files.FileURL{}, err
	}
	return s.files.DownloadURL(ctx, x.owner, hash, cmp.Or(name, hash))
}

// SetMemberAgents changes only the invited person's own switch.
func (s *Service) SetMemberAgents(ctx context.Context, x Reach, on bool) error {
	if x.Owned() {
		return kernel.Invalid("use the artifact's access settings for your own agents")
	}
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		x, err := holdShared(ctx, r, x)
		if err != nil {
			return err
		}
		if err := r.SetMemberAgents(ctx, x, on); err != nil {
			return err
		}
		if !on {
			member := MemberAccess{Owner: x.owner, ArtifactID: x.id, Person: x.caller}
			if err := member.EndRequests(ctx, r, rec.batch, s.clock.Now()); err != nil {
				return err
			}
		}
		_, err = rec.add(ctx, eventlogdomain.Event{Owner: x.caller, ThreadID: x.id, RefID: x.id, Kind: eventlogdomain.EventSharedChanged, At: s.clock.Now()})
		return err
	})
}
