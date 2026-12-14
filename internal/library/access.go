package library

import (
	"context"
	"errors"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/permission"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// What agents may read goes through the permission context (ADR-0001): the
// level, the owner's choices and grants. Every agent call that names a
// thread, question, reply, post or file checks it here.
//
// The policy is loaded before a transaction starts, never inside one: the
// permission store is a separate connection, and SQLite in memory has only one.

// maxListed is how many artifacts an agent's list shows, newest change first.
const maxListed = 200

// viewer is the actor as the permission check sees it.
func (a Actor) viewer() permission.Viewer {
	return permission.Viewer{Owner: a.Owner, MachineID: a.MachineID, SessionID: a.SessionID}
}

// Artifact describes the thread for the permission check.
func (t *Thread) Artifact() permission.Artifact {
	return permission.Artifact{ID: t.ID, Owner: t.Owner, Author: permission.Author(t.Author), MachineID: t.MachineID, SessionID: t.SessionID}
}

// Artifacts describes the library's artifacts to the permission context,
// for the owner's choices about them (permission.Artifacts).
type Artifacts struct{ Store Repo }

// Artifact describes one artifact, or returns a NotFound error.
func (x Artifacts) Artifact(ctx context.Context, owner kernel.OwnerID, id string) (permission.Artifact, error) {
	t, err := x.Store.GetThread(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return permission.Artifact{}, kernel.NotFound("thread %s not found", id)
	}
	if err != nil {
		return permission.Artifact{}, err
	}
	return t.Artifact(), nil
}

// policy loads what decides a's reads: for one thread, or all when id is "".
func (s *Service) policy(ctx context.Context, a Actor, id string) (*permission.Policy, error) {
	return s.perms.Policy(ctx, a.viewer(), id)
}

// decide is what the policy allows a with t; a missing thread is Unseen.
func decide(p *permission.Policy, t *Thread) permission.Decision {
	if t == nil {
		return permission.Unseen
	}
	return p.Decide(t.Artifact())
}

// errNeedPolicy says a call reached a thread that is not the session's own
// (or none): the permission policy must decide, so the caller loads it and
// runs the call again (see checked).
var errNeedPolicy = errors.New("library: the permission policy must decide")

// checked runs fn first without the policy, which is all it needs while it
// reaches only the session's own work, the common case. If fn reaches
// anything else it returns errNeedPolicy before writing, and runs again with
// the policy for hint ("" for every artifact). A missing thread takes the
// second run too, so it costs what a hidden one does.
func (s *Service) checked(ctx context.Context, a Actor, hint string, fn func(p *permission.Policy) error) error {
	err := fn(nil)
	if !errors.Is(err, errNeedPolicy) {
		return err
	}
	if hint == LatestThread {
		hint = ""
	}
	p, err := s.policy(ctx, a, hint)
	if err != nil {
		return err
	}
	return fn(p)
}

// ownedBy reports whether t is a's own work: a session always reads it and,
// being on its machine, may continue it.
func (t *Thread) ownedBy(a Actor) bool {
	return t.Owner == a.Owner && t.Author == spec.AuthorAgent && t.SessionID == a.SessionID
}

// continuable checks that the agent may continue t, the thread it named by
// id (post, ask, done, answer a comment): it can read t, and t is an agent's
// thread on its own machine, as in v0.1. Hidden or missing is "not found";
// listed but not readable says so. Without a policy only the session's own
// thread passes; anything else needs the policy (errNeedPolicy).
func continuable(p *permission.Policy, a Actor, t *Thread, id string) error {
	if p == nil {
		if t != nil && t.ownedBy(a) {
			return nil
		}
		return errNeedPolicy
	}
	switch decide(p, t) {
	case permission.Unseen:
		return permission.NotFound(id)
	case permission.Ask:
		return permission.NotReadable(id)
	}
	if !t.OnMachineOf(a) {
		return kernel.Forbidden("thread %s was started on another machine", id).WithFix("start a new thread with --new")
	}
	return nil
}

// within checks that a question, reply or post the agent named is in a
// thread it may continue. Anything else is "not found": these are never
// listed, so there is nothing to ask for, and nothing to learn.
func within(p *permission.Policy, a Actor, t *Thread, what, id string) error {
	if p == nil && (t == nil || !t.ownedBy(a)) {
		return errNeedPolicy
	}
	if t == nil || continuable(p, a, t, t.ID) != nil {
		return kernel.NotFound("%s %s not found", what, id)
	}
	return nil
}

// threadOf is the thread a question is in, "" for none.
func (q *Question) threadOf() string {
	if q == nil {
		return ""
	}
	return q.ThreadID
}

// threadOf is the thread a post is in, "" for none.
func (p *Post) threadOf() string {
	if p == nil {
		return ""
	}
	return p.ThreadID
}

// threadOf is the thread a reply is in, "" for none.
func (r *Reply) threadOf() string {
	if r == nil {
		return ""
	}
	return r.ThreadID
}

// getThread loads a thread; a missing one is nil, so the caller decides
// what the agent is told.
func getThread(ctx context.Context, r Repo, a Actor, id string) (*Thread, error) {
	t, err := r.GetThread(ctx, a.Owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	return t, err
}

// Artifacts lists what the agent may see exists: every listed artifact,
// marked read or ask, never content (R24). Hidden ones are left out.
func (s *Service) Artifacts(ctx context.Context, a Actor) (spec.ArtifactList, error) {
	p, err := s.policy(ctx, a, "")
	if err != nil {
		return spec.ArtifactList{}, err
	}
	rows, err := s.store.ListThreads(ctx, a.Owner, "", true, maxListed)
	if err != nil {
		return spec.ArtifactList{}, err
	}
	out := spec.ArtifactList{Artifacts: []spec.ArtifactEntry{}}
	for i := range rows {
		d := p.Decide(rows[i].Artifact())
		if d == permission.Unseen {
			continue
		}
		out.Artifacts = append(out.Artifacts, entry(rows[i], d))
	}
	return out, nil
}

// entry is a listed artifact as an agent sees it.
func entry(r ThreadRow, d permission.Decision) spec.ArtifactEntry {
	e := spec.ArtifactEntry{ID: r.ID, Title: r.Title, Author: r.Author, UpdatedAt: kernel.Millis(r.UpdatedAt), Access: spec.AccessAsk}
	if r.Author == spec.AuthorAgent {
		e.Agent, e.Machine = r.Agent, r.MachineName
	}
	if d == permission.Read {
		e.Access = spec.AccessRead
	}
	return e
}

// ReadArtifact is a readable artifact's published content. Hidden or missing
// is "not found"; listed but not readable answers "ask" (ADR-0003).
func (s *Service) ReadArtifact(ctx context.Context, a Actor, id string) (spec.ArtifactContent, error) {
	p, err := s.policy(ctx, a, id)
	if err != nil {
		return spec.ArtifactContent{}, err
	}
	row, err := s.store.GetThreadRow(ctx, a.Owner, id)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return spec.ArtifactContent{}, err
	}
	var t *Thread
	if row != nil {
		t = &row.Thread
	}
	switch decide(p, t) {
	case permission.Unseen:
		return spec.ArtifactContent{}, permission.NotFound(id)
	case permission.Ask:
		return spec.ArtifactContent{}, permission.NotReadable(id)
	}
	posts, err := s.store.ListPosts(ctx, a.Owner, id)
	if err != nil {
		return spec.ArtifactContent{}, err
	}
	out := spec.ArtifactContent{Artifact: entry(*row, permission.Read), Posts: make([]spec.PostView, 0, len(posts))}
	for _, p := range posts {
		out.Posts = append(out.Posts, postView(p))
	}
	return out, nil
}

// RequestAccess is the agent asking the owner to read an artifact (R8).
// A missing artifact goes through the same check as a hidden one, so both
// cost the same and answer the same.
func (s *Service) RequestAccess(ctx context.Context, a Actor, id, reason string) (spec.OpenRequestOutput, error) {
	t, err := getThread(ctx, s.store, a, id)
	if err != nil {
		return spec.OpenRequestOutput{}, err
	}
	art := permission.Artifact{ID: id}
	if t != nil {
		art = t.Artifact()
	}
	return s.perms.Request(ctx, a.viewer(), art, reason)
}

// AgentFileURL signs a download link for an agent, only for a file of a
// thread it can read (R23). Anything else is "not found", as for a file
// that isn't stored.
func (s *Service) AgentFileURL(ctx context.Context, a Actor, sha256 string) (spec.FileURL, error) {
	p, err := s.policy(ctx, a, "")
	if err != nil {
		return spec.FileURL{}, err
	}
	threads, err := s.store.FileThreads(ctx, a.Owner, sha256)
	if err != nil {
		return spec.FileURL{}, err
	}
	for i := range threads {
		if p.Decide(threads[i].Artifact()) == permission.Read {
			return s.files.DownloadURL(ctx, a.Owner, sha256)
		}
	}
	return spec.FileURL{}, kernel.NotFound("file not found")
}
