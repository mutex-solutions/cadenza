package library

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// NoteText is the newest version of a note, never its draft. A save made from
// it names Version.
type NoteText struct {
	ArtifactID string
	Version    int
	Title      string
	Body       string
	Files      []media.FileRef
	CreatedAt  int64
}

// OpenShared is the artifact with everything in it, as its owner sees it or as
// an invited person does.
func (s *Service) OpenShared(ctx context.Context, x Reach) (ThreadView, error) {
	if x.Agent() {
		return ThreadView{}, kernel.NotFound("artifact not found")
	}
	if x.Owned() {
		return s.ThreadView(ctx, x.owner, x.id)
	}
	v, err := s.threadView(ctx, x.owner, x.id, x.caller)
	if err != nil {
		return v, err
	}
	marks, err := s.store.MemberMarks(ctx, x)
	if err != nil {
		return ThreadView{}, err
	}
	opens, err := s.opens(ctx, x.caller, v.Replies)
	if err != nil {
		return ThreadView{}, err
	}
	return memberView(v, marks, opens, x.Role() == librarydomain.RoleEdit)
}

func viewerPosts(posts []PostView) error {
	for _, p := range posts {
		for i := range p.Attachments {
			a := &p.Attachments[i]
			if a.File != nil {
				f := a.File.ForViewer()
				a.File = &f
			}
			if len(a.Data) != 0 {
				view, err := template.ForViewer(a.Data)
				if err != nil {
					return err
				}
				a.Data = view
			}
		}
	}
	return nil
}

// opens says which of the artifacts attached to replies the person may open.
// It looks up no more per reply than one can attach.
func (s *Service) opens(ctx context.Context, person kernel.OwnerID, replies []ReplyView) (map[string]bool, error) {
	out := map[string]bool{}
	for i := range replies {
		for _, id := range replies[i].Artifacts[:min(len(replies[i].Artifacts), MaxReplyArtifacts)] {
			if len(out) == 1000 {
				return out, nil
			}
			if _, asked := out[id]; asked {
				continue
			}
			_, err := s.Resolve(ctx, Caller{Account: person}, id, librarydomain.RoleView)
			if err != nil && !kernel.Is(err, kernel.KindNotFound) {
				return nil, err
			}
			out[id] = err == nil
		}
	}
	return out, nil
}

// memberView is v for an invited person: every version, question and answer.
// It leaves out what is about the owner's account and not the artifact: the
// draft, the names of computers, session ids, who archived it, where
// a file came from, and attached artifacts the person can't open.
func memberView(v ThreadView, marks Marks, opens map[string]bool, canEdit bool) (ThreadView, error) {
	if !canEdit {
		if err := viewerPosts(v.Posts); err != nil {
			return ThreadView{}, err
		}
	}
	v.Draft, v.Titled, v.ArchivedBy, v.Origin = nil, nil, nil, nil
	v.Thread.Machine, v.Thread.Unpublished = "", false
	v.Thread.Unread = lastWord(v) > kernel.Millis(marks.ReadAt)
	for i := range v.Posts {
		if by := v.Posts[i].MadeBy; by != nil {
			v.Posts[i].MadeBy = &MadeBy{Kind: by.Kind, Agent: by.Agent, Ended: by.Ended}
		}
	}
	for i := range v.Questions {
		v.Questions[i].AskedBy = agentOnly(v.Questions[i].AskedBy)
	}
	for i := range v.Replies {
		r := &v.Replies[i]
		r.From, r.To = "", agentOnly(r.To)
		r.Artifacts = slices.DeleteFunc(slices.Clone(r.Artifacts), func(id string) bool { return !opens[id] })
		r.Files = slices.Clone(r.Files)
		for j := range r.Files {
			if !canEdit {
				r.Files[j].FileRef = r.Files[j].ForViewer()
			}
			r.Files[j].Path, r.Files[j].URL = "", "" // they get files by their own call
		}
	}
	return v, nil
}

// lastWord is when something was last added to the artifact. A comment and
// the agent's reply to one don't move the artifact's own time.
func lastWord(v ThreadView) int64 {
	at := v.Thread.UpdatedAt
	for i := range v.Replies {
		at = max(at, v.Replies[i].CreatedAt, v.Replies[i].AgentReplyAt)
	}
	return at
}

// agentOnly is the agent's name without its session and computer.
func agentOnly(a *AgentRef) *AgentRef {
	if a == nil {
		return nil
	}
	return &AgentRef{Agent: a.Agent, Ended: a.Ended}
}

// SharedFile signs a link to a file one of the artifact's versions or replies
// shows, which downloads as name. Any other file is "not found", also one the
// owner has elsewhere.
func (s *Service) SharedFile(ctx context.Context, x Reach, sha256, name string) (files.FileURL, error) {
	if !media.ValidSHA256(sha256) {
		return files.FileURL{}, kernel.NotFound("file not found")
	}
	if x.Agent() {
		return s.agentOriginalFile(ctx, x, sha256, name)
	}
	shown, err := s.store.ShownFiles(ctx, x.owner, x.id)
	if err != nil {
		return files.FileURL{}, err
	}
	if !slices.Contains(shown, sha256) {
		return files.FileURL{}, kernel.NotFound("file not found")
	}
	return s.files.DownloadURL(ctx, x.owner, sha256, cmp.Or(name, sha256))
}

// NoteText is the newest version of a note. Reading it keeps no draft as a
// version: what the owner is still writing stays the owner's.
func (s *Service) NoteText(ctx context.Context, x Reach) (NoteText, error) {
	if x.Agent() {
		return NoteText{}, kernel.NotFound("artifact not found")
	}
	t := x.readThread
	if t == nil {
		var err error
		t, err = s.store.GetThread(ctx, x.owner, x.id)
		if err != nil {
			return NoteText{}, err
		}
	}
	if !t.isNote() {
		return NoteText{}, kernel.NotFound("this artifact is not a note")
	}
	p, err := latestPost(ctx, s.store, t)
	if err != nil {
		return NoteText{}, err
	}
	if p == nil {
		return NoteText{}, kernel.NotFound("this note has no version yet")
	}
	refs := attachedFiles(*p)
	if !x.Owned() && x.Role() != librarydomain.RoleEdit {
		for i, f := range refs {
			refs[i] = f.ForViewer()
		}
	}
	return NoteText{ArtifactID: t.ID, Version: p.Seq, Title: p.Title, Body: p.Summary, Files: refs,
		CreatedAt: kernel.Millis(p.CreatedAt)}, nil
}

// StarShared stars the artifact for whoever calls, or takes the star away: the
// owner's star and an invited person's are apart.
func (s *Service) StarShared(ctx context.Context, x Reach, on bool) error {
	if x.Owned() && on {
		return s.Star(ctx, x.owner, x.id)
	}
	if x.Owned() {
		return s.Unstar(ctx, x.owner, x.id)
	}
	var at time.Time
	if on {
		at = s.clock.Now()
	}
	return s.markShared(ctx, x, func(r Repo, x Reach) error { return r.StarForMember(ctx, x, at) })
}

// ReadShared marks the artifact read for whoever calls, and for nobody else.
func (s *Service) ReadShared(ctx context.Context, x Reach) error {
	if x.Owned() {
		return s.MarkRead(ctx, x.owner, x.id)
	}
	return s.markShared(ctx, x, func(r Repo, x Reach) error {
		t, err := r.GetThread(ctx, x.owner, x.id)
		if err != nil {
			return err
		}
		return r.MarkMemberRead(ctx, x, t.seenAt(s.clock.Now()))
	})
}

func (s *Service) markShared(ctx context.Context, x Reach, mark func(Repo, Reach) error) error {
	return s.store.InTx(ctx, func(r Repo) error {
		x, err := holdShared(ctx, r, x)
		if err != nil {
			return err
		}
		return mark(r, x)
	})
}
