package library

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// What agents may read goes through the permission context: the
// level, the owner's choices and grants. Every agent call that names a
// thread, question, reply, post or file checks it here.
//
// The policy is loaded before a transaction starts, never inside one: the
// permission store is a separate connection, and SQLite in memory has only one.

// maxListed is how many artifacts an agent's list shows, newest change first.
const maxListed = 200

func (a Actor) viewer() permissiondomain.Viewer {
	return permissiondomain.Viewer{Owner: a.Owner, MachineID: a.MachineID, SessionID: a.SessionID}
}

// Artifact describes the thread for the permission check.
func (t *Thread) Artifact() permissiondomain.Artifact {
	return permissiondomain.Artifact{ID: t.ID, Owner: t.Owner, Author: permissiondomain.Author(t.Author), MachineID: t.MachineID, SessionID: t.SessionID,
		CreatedAt: t.CreatedAt, Unpublished: t.Unpublished, Editable: t.editable()}
}

// editable reports whether the owner can let an agent edit the artifact: an
// agent's work or the owner's canvas, never an upload or a copy.
func (t *Thread) editable() bool {
	return t.Author == permissiondomain.AuthorAgent || t.OwnerMade() && t.Kind == librarydomain.KindCanvas
}

// Artifacts describes the library's artifacts to the permission context,
// for the owner's choices about them (permission.Artifacts).
type Artifacts struct{ Store Repo }

// Artifact describes one artifact, or returns a NotFound error.
func (x Artifacts) Artifact(ctx context.Context, owner kernel.OwnerID, id string) (permissiondomain.Artifact, error) {
	t, err := x.Store.GetThread(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return permissiondomain.Artifact{}, kernel.NotFound("artifact %s not found", id)
	}
	if err != nil {
		return permissiondomain.Artifact{}, err
	}
	return t.Artifact(), nil
}

// policy loads what decides a's reads: for one thread, or all when id is "".
func (s *Service) policy(ctx context.Context, a Actor, id string) (*permissiondomain.Policy, error) {
	return s.perms.Policy(ctx, a.viewer(), id)
}

// decide is what the policy allows a with t; a missing thread is Unseen.
func decide(p *permissiondomain.Policy, t *Thread) permissiondomain.Decision {
	if t == nil {
		return permissiondomain.Unseen
	}
	return p.Decide(t.Artifact())
}

// errNeedPolicy says a call reached a thread that is not the session's own
// (or none): the permission policy and the holding session must decide, so
// the caller loads them and runs the call again (see checked).
var errNeedPolicy = errors.New("library: the permission policy must decide")

// gate is what decides whether an agent may continue a thread. On the first
// run it has nothing loaded and passes only the session's own threads,
// noting the holders of any others; the second run has the policy and those
// holders.
type gate struct {
	policy  *permissiondomain.Policy
	holders map[string]Holder // by session id
	need    []string          // first run: holders to look up
	now     time.Time
}

func (g *gate) loaded() bool { return g.policy != nil }

// checked runs fn first with nothing loaded, which is all it needs while it
// reaches only the session's own work, the common case. If fn reaches
// anything else it returns errNeedPolicy before writing, and runs again with
// the policy for hint ("" for every artifact) and the holders it noted. A
// missing thread takes the second run too, so it costs what a hidden one does.
func (s *Service) checked(ctx context.Context, a Actor, hint string, fn func(g *gate) error) error {
	first := &gate{now: s.clock.Now()}
	err := fn(first)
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
	holders, err := s.holders(ctx, a.Owner, first.need)
	if err != nil {
		return err
	}
	err = fn(&gate{policy: p, holders: holders, now: first.now})
	if errors.Is(err, errNeedPolicy) {
		return kernel.Conflict("the artifact changed hands while you posted").WithFix("try again")
	}
	return err
}

// holders looks up the sessions holding the threads a call reached. With
// none it still makes one lookup, so a missing thread costs what another
// session's does.
func (s *Service) holders(ctx context.Context, owner kernel.OwnerID, ids []string) (map[string]Holder, error) {
	if len(ids) == 0 {
		ids = []string{""}
	}
	out := map[string]Holder{}
	for _, id := range ids {
		if _, done := out[id]; done {
			continue
		}
		as, err := s.sessions.Session(ctx, owner, id)
		switch {
		case kernel.Is(err, kernel.KindNotFound):
			out[id] = Holder{}
		case err != nil:
			return nil, err
		default:
			out[id] = Holder{Found: true, Agent: as.Agent, Revoked: as.RevokedAt != nil, LastUsed: as.LastUsedAt}
		}
	}
	return out, nil
}

// owns reports whether t is a's own work: a session always reads and
// continues it.
func (t *Thread) owns(a Actor) bool {
	return t.Owner == a.Owner && t.Author == permissiondomain.AuthorAgent && t.SessionID == a.SessionID
}

// hand is how a session may write to a thread.
type hand int

const (
	handOwn   hand = iota + 1 // the thread is the session's
	handAdopt                 // its agent's earlier session's, after /clear
	handEdit                  // the owner let this session edit it
)

// mayWrite checks that the agent may write to t, the thread it named by id
// (post, ask, done, answer a comment, wait), and says how: its own, its
// agent's earlier session's after /clear (Thread.ContinuableBy), or one the
// owner let this session edit. Reading never implies writing. Hidden or
// missing is "not found"; listed but not readable says so; readable but
// another session's says how to ask.
func mayWrite(g *gate, a Actor, t *Thread, id string) (hand, error) {
	if t != nil && t.owns(a) {
		return handOwn, nil
	}
	if !g.loaded() {
		if t != nil {
			g.need = append(g.need, t.SessionID)
		}
		return 0, errNeedPolicy
	}
	if t != nil && t.SessionID != "" {
		h, ok := g.holders[t.SessionID]
		if !ok {
			return 0, errNeedPolicy // the thread changed hands between the runs
		}
		if t.ContinuableBy(a, h, g.now) && g.policy.Adoptable(t.Artifact()) {
			return handAdopt, nil
		}
	}
	if t != nil && g.policy.MayEdit(t.Artifact()) {
		return handEdit, nil
	}
	switch decide(g.policy, t) {
	case permissiondomain.Unseen:
		return 0, permission.NotFound(id)
	case permissiondomain.Ask:
		return 0, permission.NotReadable(id)
	}
	if !t.editable() {
		return 0, kernel.Forbidden("artifact %s is a file your human added, which agents can't change", id).
			WithFix("post without --artifact, which starts a new artifact")
	}
	return 0, notYours("artifact", id)
}

// continuable is mayWrite for a caller that doesn't need to know how.
func continuable(g *gate, a Actor, t *Thread, id string) error {
	_, err := mayWrite(g, a, t, id)
	return err
}

// stillEditable checks, with the artifact locked, that the owner has not
// taken editing away since the policy was read: removing it takes the same
// lock, so a post is in before the removal or refused.
func stillEditable(ctx context.Context, r Repo, a Actor, h hand, t *Thread) error {
	if h != handEdit {
		return nil
	}
	ok, err := r.MayEdit(ctx, a.Owner, t.ID, a.SessionID)
	if err != nil || ok {
		return err
	}
	return kernel.Forbidden("your human took editing of artifact %s away", t.ID).
		WithFix("carry on in an artifact of your own: post without --artifact")
}

// onlyVersions refuses anything but a new version on the owner's canvas: its
// questions and its review are the owner's own.
func onlyVersions(h hand, t *Thread, what string) error {
	if h != handEdit || !t.OwnerMade() {
		return nil
	}
	return kernel.Forbidden("artifact %s is your human's canvas: you can add a version to it, not %s", t.ID, what).
		WithFix("post the new text with --artifact %s; ask in an artifact of your own", t.ID)
}

// within checks that a question, reply or post the agent named is in a
// thread it may continue. Unseen is "not found", as for a missing one.
func within(g *gate, a Actor, t *Thread, what, id string) error {
	err := continuable(g, a, t, id)
	switch {
	case err == nil, errors.Is(err, errNeedPolicy):
		return err
	case kernel.Is(err, kernel.KindNotFound):
		return kernel.NotFound("%s %s not found", what, id)
	}
	return notYours(what, id)
}

// notYours is the error for writing to what another agent session holds.
func notYours(what, id string) error {
	return kernel.Forbidden("%s %s belongs to another agent session; you can read it, not edit it", what, id).
		WithFix("ask your human: `cadenza open <artifact id> --edit --reason \"…\"`; or post without --artifact, which starts a new artifact")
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

// getThreadForUpdate is getThread under the thread's row lock.
func getThreadForUpdate(ctx context.Context, r Repo, a Actor, id string) (*Thread, error) {
	t, err := r.GetThreadForUpdate(ctx, a.Owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	return t, err
}

// maxListPages bounds how many pages Artifacts reads to fill its list when
// many rows are hidden from the agent.
const maxListPages = 10

// Artifacts lists what the agent may see exists: the newest maxListed listed
// artifacts, marked read or ask, never content. Hidden ones are left
// out without taking a place: it reads more pages until the list is full.
func (s *Service) Artifacts(ctx context.Context, a Actor) (ArtifactList, error) {
	p, err := s.policy(ctx, a, "")
	if err != nil {
		return ArtifactList{}, err
	}
	return s.listVisible(ctx, a, p, maxListed)
}

// listVisible reads pages of want rows until want of them are visible to
// the policy's viewer, the library ends, or maxListPages pass.
func (s *Service) listVisible(ctx context.Context, a Actor, p *permissiondomain.Policy, want int) (ArtifactList, error) {
	out := ArtifactList{Artifacts: []ArtifactEntry{}}
	seen := map[string]bool{}
	for page := 0; page < maxListPages && len(out.Artifacts) < want; page++ {
		rows, err := s.store.ListThreadsPage(ctx, a.Owner, page*want, want)
		if err != nil {
			return ArtifactList{}, err
		}
		for i := range rows {
			d := p.Decide(rows[i].Artifact())
			if d == permissiondomain.Unseen || seen[rows[i].ID] || len(out.Artifacts) == want {
				continue
			}
			seen[rows[i].ID] = true
			out.Artifacts = append(out.Artifacts, entry(rows[i], d))
		}
		if len(rows) < want {
			break
		}
	}
	return out, nil
}

// entry is a listed artifact as an agent sees it.
func entry(r ThreadRow, d permissiondomain.Decision) ArtifactEntry {
	e := ArtifactEntry{ID: r.ID, Title: r.Title, Author: r.Author, UpdatedAt: kernel.Millis(r.UpdatedAt), Access: AccessAsk,
		Kind: r.Kind, Version: r.Posts}
	if r.Author == permissiondomain.AuthorAgent {
		e.Agent, e.Machine = r.Agent, r.MachineName
	}
	if d == permissiondomain.Read {
		e.Access = AccessRead
	}
	return e
}

// ReadArtifact is a readable artifact's published content. Hidden or missing
// is "not found"; listed but not readable answers "ask".
func (s *Service) ReadArtifact(ctx context.Context, a Actor, id string) (ArtifactContent, error) {
	p, err := s.policy(ctx, a, id)
	if err != nil {
		return ArtifactContent{}, err
	}
	row, err := s.store.GetThreadRow(ctx, a.Owner, id)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return ArtifactContent{}, err
	}
	var t *Thread
	if row != nil {
		t = &row.Thread
	}
	switch decide(p, t) {
	case permissiondomain.Unseen:
		return ArtifactContent{}, permission.NotFound(id)
	case permissiondomain.Ask:
		return ArtifactContent{}, permission.NotReadable(id)
	}
	posts, err := s.store.ListPosts(ctx, a.Owner, id)
	if err != nil {
		return ArtifactContent{}, err
	}
	out := ArtifactContent{Artifact: entry(*row, permissiondomain.Read), Version: latestVersion(posts),
		Posts: make([]PostView, 0, len(posts)), CanEdit: t.owns(a) || p.MayEdit(t.Artifact())}
	out.Artifact.Version = out.Version
	for _, post := range published(row.Thread, posts) {
		pv := withMaker(postView(post), post, t)
		pv.QuestionOnly = post.Question
		out.Posts = append(out.Posts, pv)
	}
	if out.CanEdit {
		if out.Decisions, err = s.decisions(ctx, a, t, posts); err != nil {
			return ArtifactContent{}, err
		}
	}
	return out, nil
}

// AccessRequestState is where the agent's own access request stands.
func (s *Service) AccessRequestState(ctx context.Context, a Actor, id string) (permission.OpenRequestOutput, error) {
	return s.perms.RequestState(ctx, a.viewer(), id)
}

// published is what an agent reads of t's posts: every round of an
// agent's work, and only the latest version of the owner's upload or
// canvas. Earlier versions stay, for the owner.
func published(t Thread, posts []Post) []Post {
	if !t.OwnerMade() || len(posts) == 0 {
		return posts
	}
	return posts[len(posts)-1:]
}

// RequestAccess is the agent asking the owner to read an artifact, or with
// edit to add versions to it. A missing artifact goes through the same
// check as a hidden one, so both cost the same and answer the same.
func (s *Service) RequestAccess(ctx context.Context, a Actor, id, reason string, edit bool) (permission.OpenRequestOutput, error) {
	t, err := getThread(ctx, s.store, a, id)
	if err != nil {
		return permission.OpenRequestOutput{}, err
	}
	art := permissiondomain.Artifact{ID: id}
	if t != nil {
		art = t.Artifact()
	}
	if edit && t != nil && t.owns(a) {
		return permission.OpenRequestOutput{Status: permissiondomain.OpenEditable, Wants: permission.WantsEdit}, nil
	}
	return s.perms.Request(ctx, a.viewer(), art, reason, edit)
}

// AgentFileURL signs a download link for an agent, only for a file of a
// thread it can read. Anything else is "not found", as for a file
// that isn't stored. It downloads as name, the caller's own word for it: the
// name on record may come from an artifact the agent can't read.
func (s *Service) AgentFileURL(ctx context.Context, a Actor, sha256, name string) (files.FileURL, error) {
	p, err := s.policy(ctx, a, "")
	if err != nil {
		return files.FileURL{}, err
	}
	ok, err := s.fileReadable(ctx, p, a.Owner, sha256)
	if err != nil {
		return files.FileURL{}, err
	}
	if !ok {
		return files.FileURL{}, kernel.NotFound("file not found")
	}
	return s.files.DownloadURL(ctx, a.Owner, sha256, cmp.Or(name, sha256))
}
