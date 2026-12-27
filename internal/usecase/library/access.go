package library

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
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
	return t.Author == permissiondomain.AuthorAgent || t.OwnerMade() && (t.Kind == librarydomain.KindCanvas || t.Kind == librarydomain.KindDrawing)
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
// (or none): the permission policy must decide, so the caller loads it and
// runs the call again (see checked).
var errNeedPolicy = errors.New("library: the permission policy must decide")

// gate is what decides whether an agent may continue a thread. On the first
// run it has nothing loaded and passes only the session's own threads; the
// second run has the policy.
type gate struct {
	policy *permissiondomain.Policy
}

func (g *gate) loaded() bool { return g.policy != nil }

// checked runs fn first with nothing loaded, which is all it needs while it
// reaches only the session's own work, the common case. If fn reaches
// anything else it returns errNeedPolicy before writing, and runs again with
// the policy for hint ("" for every artifact). A missing thread takes the
// second run too, so it costs what a hidden one does.
func (s *Service) checked(ctx context.Context, a Actor, hint string, fn func(g *gate) error) error {
	err := fn(&gate{})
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
	return fn(&gate{policy: p})
}

// owns reports whether t is a's own work: the session that made it always
// reads and continues it. No other session does by itself, not even its
// agent's next one on the same machine: that one asks, like any other.
func (t *Thread) owns(a Actor) bool {
	return t.Owner == a.Owner && t.Author == permissiondomain.AuthorAgent && t.SessionID == a.SessionID
}

// hand is how a session may write to a thread.
type hand int

const (
	handOwn  hand = iota + 1 // the thread is the session's
	handEdit                 // the owner lets this session edit it
)

// mayWrite checks that the agent may write to t, the thread it named by id
// (post, ask, done, answer a comment, wait), and says how: its own, or one
// the owner lets this session edit (a grant, or the account's setting).
// Reading never implies writing. Hidden or missing is "not found"; listed
// but not readable, and readable but another session's, say how to ask.
func mayWrite(g *gate, a Actor, t *Thread, id string) (hand, error) {
	if t != nil && t.owns(a) {
		return handOwn, nil
	}
	if !g.loaded() {
		return 0, errNeedPolicy
	}
	if t != nil && g.policy.MayEdit(t.Artifact()) {
		return handEdit, nil
	}
	switch decide(g.policy, t) {
	case permissiondomain.Unseen:
		return 0, permission.NotFound(id)
	case permissiondomain.Ask:
		return 0, notYours("artifact", id, t, false)
	}
	return 0, notYours("artifact", id, t, true)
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
	ctx, endSpan := tracework.Start(ctx, "permission.edit")
	defer endSpan()
	if h != handEdit {
		return nil
	}
	// The caller's key was checked for this request: no idle limit here.
	p, err := r.SessionPolicy(ctx, t.Owner, a.SessionID, t.ID, time.Time{})
	if err != nil || p.MayEdit(t.Artifact()) {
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

// stillReads reports whether a may read the thread of something it sent
// before. A repeated call then answers in full; else only that it was stored.
func (s *Service) stillReads(ctx context.Context, a Actor, id string) (bool, error) {
	t, err := getThread(ctx, s.store, a, id)
	if err != nil || t == nil {
		return false, err
	}
	if t.owns(a) {
		return true, nil
	}
	p, err := s.policy(ctx, a, id)
	if err != nil {
		return false, err
	}
	return decide(p, t) == permissiondomain.Read, nil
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
	return notYours(what, id, t, decide(g.policy, t) == permissiondomain.Read)
}

// notYours is the error for writing to t, or to the question, reply or post
// id in it, which the session may not edit: it says whose t is and how to ask.
func notYours(what, id string, t *Thread, readable bool) error {
	if !t.editable() {
		return kernel.Forbidden("artifact %s is a file your human added, which agents can't change", t.ID).
			WithFix("post without --artifact, which starts a new artifact")
	}
	where := "artifact " + t.ID
	if what != "artifact" {
		where = fmt.Sprintf("%s %s is in artifact %s, which", what, id, t.ID)
	}
	whose := "was made in another agent session (a new session after /clear counts as another)"
	if t.OwnerMade() {
		whose = "is your human's canvas"
	}
	can := "you can read it, not edit it"
	if !readable {
		can = "you can't read or edit it yet"
	}
	return kernel.Forbidden("%s %s; %s", where, whose, can).
		WithFix("ask your human: `cadenza open %s --edit --reason \"…\"` "+newerCLI+"; or post without --artifact, which starts a new artifact", t.ID)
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
	var p *permissiondomain.Policy
	var err error
	if a.Originals {
		// Bind both the member and the machine to the live session, as on open.
		p, err = s.store.SessionPolicy(ctx, a.Owner, a.SessionID, "", liveSince(s.clock.Now()))
	} else {
		p, err = s.policy(ctx, a, "")
	}
	if err != nil {
		return ArtifactList{}, err
	}
	out, err := s.listVisible(ctx, a, p, maxListed)
	if err != nil || !a.Originals {
		return out, err
	}
	return s.includeOriginals(ctx, a, p, out)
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
		Kind: r.Kind, Version: r.LatestVersion}
	if r.Author == permissiondomain.AuthorAgent {
		e.Agent, e.Machine = r.Agent, r.MachineName
	}
	if d == permissiondomain.Read {
		e.Access = AccessRead
	}
	return e
}

// ReadArtifact is a readable artifact's published content. Hidden or missing
// is "not found"; listed but not readable answers "ask". before is an earlier
// answer's DecisionsBefore, "" for the latest decisions.
func (s *Service) ReadArtifact(ctx context.Context, a Actor, id, before string) (ArtifactContent, error) {
	row, err := s.store.GetThreadRow(ctx, a.Owner, id)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return ArtifactContent{}, err
	}
	if row == nil && a.Originals {
		return s.readOriginal(ctx, a, id)
	}
	// A shared original checks its own session policy under the artifact
	// lock. Only a thread in this workspace uses this policy.
	p, err := s.policy(ctx, a, id)
	if err != nil {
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
	return s.readOwn(ctx, a, row, p, before)
}

func (s *Service) readOwn(ctx context.Context, a Actor, row *ThreadRow, p *permissiondomain.Policy, before string) (ArtifactContent, error) {
	t := &row.Thread
	if t.OwnerMade() {
		if err := s.KeepNote(ctx, t.Owner, t.ID); err != nil {
			return ArtifactContent{}, err
		}
	}
	posts, err := s.postsForRead(ctx, t)
	if err != nil {
		return ArtifactContent{}, err
	}
	out := ArtifactContent{Artifact: entry(*row, permissiondomain.Read), Version: latestVersion(posts), CanEdit: t.owns(a) || p.MayEdit(t.Artifact())}
	out.Artifact.Version = out.Version
	if out.Posts, err = s.publishedViews(ctx, a.Owner, t, posts); err != nil {
		return ArtifactContent{}, err
	}
	if !out.CanEdit {
		if err := viewerPosts(out.Posts); err != nil {
			return ArtifactContent{}, err
		}
	}
	if out.CanEdit {
		if out.Decisions, out.DecisionsBefore, err = s.decisions(ctx, a, t, posts, before); err != nil {
			return ArtifactContent{}, err
		}
	}
	return out, nil
}

// Only the owner's agents get maker details. Every agent gets the server's
// description of an invited writer before the text.
func (s *Service) publishedViews(ctx context.Context, reader kernel.OwnerID, t *Thread, posts []Post) ([]PostView, error) {
	posts = published(*t, posts)
	out, who := make([]PostView, 0, len(posts)), s.sayers()
	for _, post := range posts {
		pv := postView(post)
		from, err := who.of(ctx, post.Author, post.AuthorAgent)
		if err != nil {
			return nil, err
		}
		if reader == t.Owner {
			pv = withMaker(pv, post, t)
			pv.MadeBy.From = from
		} else if from != "" {
			pv.MadeBy = &MadeBy{Kind: MadeByPerson, From: from}
		}
		pv.QuestionOnly = post.Question
		pv.BaseVersion = post.BaseSeq
		showTypes(pv.Attachments)
		out = append(out, pv)
	}
	return out, nil
}

// showTypes gives attached files the type their name says, for agents.
func showTypes(attachments []AttachmentView) {
	for i, at := range attachments {
		if at.File != nil {
			shown := at.File.Shown()
			attachments[i].File = &shown
		}
	}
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
	if t == nil && a.Originals && !edit {
		o, d, err := s.agentOriginal(ctx, s.store, a.caller(), id)
		if err != nil {
			return permission.OpenRequestOutput{}, err
		}
		if d != permissiondomain.Unseen {
			art = o.ReadAs(a.Owner)
		}
	}
	if t != nil {
		art = t.Artifact()
	}
	if edit && t != nil && t.owns(a) {
		return permission.OpenRequestOutput{Status: permissiondomain.OpenEditable, Wants: permission.WantsEdit}, nil
	}
	out, err := s.perms.Request(ctx, a.viewer(), art, reason, edit)
	if edit && t == nil && a.Originals {
		err = s.noVersions(ctx, a, id, err)
	}
	return out, err
}

// AgentFileURL signs a download link for an agent, only for a file of a
// thread it can read, except those your human sent to another session with a
// reply. Anything else is "not found", as for a file
// that isn't stored. It downloads as name, the caller's own word for it: the
// name on record may come from an artifact the agent can't read.
func (s *Service) AgentFileURL(ctx context.Context, a Actor, sha256, name string) (files.FileURL, error) {
	p, err := s.policy(ctx, a, "")
	if err != nil {
		return files.FileURL{}, err
	}
	ok, err := s.fileReadable(ctx, p, a, sha256)
	if err != nil {
		return files.FileURL{}, err
	}
	if !ok {
		return files.FileURL{}, kernel.NotFound("file not found")
	}
	return s.files.DownloadURL(ctx, a.Owner, sha256, cmp.Or(name, sha256))
}
