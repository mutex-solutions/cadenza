package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// PostGrace gives an agent time to finish or ask about the version it just
// posted. Its question or finish is announced immediately instead.
const PostGrace = 2 * time.Second

// EventInfo is what a notification about an event needs: who and where, and
// the short title the agent chose. Never the work itself.
type EventInfo struct {
	ThreadID     string
	ThreadStatus string
	Agent        string // display name, e.g. "Claude Code"
	Machine      string
	Title        string // the agent's notify title, post title or thread title
	Waiting      bool   // a question the agent is blocked on
	Review       bool   // a question that asks for the owner's OK
	FirstPost    bool
	Asks         bool // a post that asks a question, which notifies too
	Questions    int  // how many questions were sent together with the post
	OnlyAsks     bool // a post that is only its question
	// Question is the text of the question asked, on one line and without its
	// Markdown signs; the first still open of several. Empty for somebody
	// else's artifact.
	Question string
	Synced   bool // a public link that keeps up to date

	// Owner is whose artifact it is when it is somebody else's, and SharedBy
	// their name, which stands where a notification names your computer.
	Owner    kernel.OwnerID
	SharedBy string
	// ViewOnly: the person can't answer, so a question asks them nothing.
	ViewOnly bool
	ByLink   bool // the person came in by a share link

	// Person is the invited person who did it, and Did what, as a trace
	// action; both empty when the owner did it or it needs no word.
	Person kernel.OwnerID
	Did    string
	// Mention is the notice for somebody named, for an invitation an agent
	// made, or for a question about one. Handle is never written into the event.
	Mention, Handle string
}

// Describe looks up what an event is about. For an access request, the
// agent and machine are the requester's, and the title is left out: the
// artifact's title is not the agent's to show, and its reason is unverified.
// A publish request also names the requester (e.SessionID), with the title: the
// requester can read the artifact.
//
// For somebody the artifact was opened to it says what they may see, and it is
// not found once they can't open it any more, however long the event waited.
func (s *Service) Describe(ctx context.Context, e eventlogdomain.Event) (EventInfo, error) {
	info, err := s.describe(ctx, e)
	if !kernel.Is(err, kernel.KindNotFound) || e.ThreadID == "" {
		return info, err
	}
	x, reachErr := s.Resolve(ctx, Caller{Account: e.Owner}, e.ThreadID, librarydomain.RoleView)
	if kernel.Is(reachErr, kernel.KindNotFound) || reachErr == nil && x.Owned() {
		return EventInfo{}, err
	}
	if reachErr != nil {
		return EventInfo{}, reachErr
	}
	return s.describeShared(ctx, x, e)
}

// describeShared is describe for an invited person: without the owner's
// computers, and without the title an agent wrote for the owner's phone.
func (s *Service) describeShared(ctx context.Context, x Reach, e eventlogdomain.Event) (EventInfo, error) {
	e.Owner = x.owner
	info, err := s.describe(ctx, e)
	if err != nil {
		return EventInfo{}, err
	}
	if e.Kind == eventlogdomain.EventQuestionAsked {
		t, err := s.store.GetThread(ctx, x.owner, x.id)
		if err != nil {
			return EventInfo{}, err
		}
		info.Title, info.Question = t.Title, ""
	}
	info.Machine, info.Owner = "", x.owner
	info.ViewOnly = !librarydomain.RoleMay(x.role, librarydomain.RoleEdit)
	return info, nil
}

// Opens reports whether the account can open the artifact now, its own or
// somebody else's.
func (s *Service) Opens(ctx context.Context, account kernel.OwnerID, artifactID string) (bool, error) {
	_, err := s.Resolve(ctx, Caller{Account: account}, artifactID, librarydomain.RoleView)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) describe(ctx context.Context, e eventlogdomain.Event) (EventInfo, error) {
	if e.Kind == eventlogdomain.EventAccessRequested {
		return s.describeRequester(ctx, e)
	}
	row, err := s.store.GetThreadRow(ctx, e.Owner, e.ThreadID)
	if err != nil {
		return EventInfo{}, err
	}
	info := EventInfo{ThreadID: row.ID, ThreadStatus: row.Status, Agent: accessdomain.AgentLabel(row.Agent), Machine: row.MachineName, Title: row.Title}
	switch e.Kind {
	case eventlogdomain.EventPublishRequested:
		// Any agent that can read the artifact may ask, not only its author.
		asker, err := s.describeRequester(ctx, e)
		if err != nil {
			return info, err
		}
		info.Agent, info.Machine = asker.Agent, asker.Machine
	case eventlogdomain.EventQuestionAsked:
		if err := s.describeQuestion(ctx, e, &info); err != nil {
			return info, err
		}
	case eventlogdomain.EventReplyAdded, eventlogdomain.EventArtifactPublished:
		return info, s.describePerson(ctx, e, &info)
	case eventlogdomain.EventPostAdded:
		return s.describePost(ctx, e, row, info)
	}
	return info, nil
}

func (s *Service) describePost(ctx context.Context, e eventlogdomain.Event, row *ThreadRow, info EventInfo) (EventInfo, error) {
	p, err := s.store.GetPost(ctx, e.Owner, e.RefID)
	if err != nil {
		return info, err
	}
	if row.Status == librarydomain.ThreadReady && p.Seq == row.NextSeq-1 && row.UpdatedAt.Sub(p.CreatedAt) <= PostGrace {
		return info, kernel.NotFound("the finish announces this post")
	}
	info.FirstPost = p.Seq == 1
	if p.ByGrant {
		// Another agent than the one that made the artifact added it.
		info.Agent, info.Machine = accessdomain.AgentLabel(p.ByAgent), p.ByMachine
	}
	if err := s.describeAsk(ctx, e.Owner, p, &info); err != nil {
		return info, err
	}
	if p.Title != "" {
		info.Title = p.Title
	}
	return info, nil
}

// describeQuestion fills in who asks, what the notification is titled and what was sent with the question.
func (s *Service) describeQuestion(ctx context.Context, e eventlogdomain.Event, info *EventInfo) error {
	q, err := s.store.GetQuestion(ctx, e.Owner, e.RefID)
	if err != nil {
		return err
	}
	if q.Ordinal == 0 && !q.Open() {
		return kernel.NotFound("the question is closed")
	}
	info.Waiting, info.Review, info.Question = q.Waiting, q.Review, shownQuestion(q.Text)
	if q.ByGrant {
		// Another agent than the one that made the artifact asks.
		if info.Agent, info.Machine, err = s.sessionLabel(ctx, e.Owner, q.SessionID); err != nil {
			return err
		}
	}
	if q.NotifyTitle != "" {
		info.Title = q.NotifyTitle
	}
	if q.Ordinal > 0 {
		open, err := s.sentWith(ctx, q)
		if err != nil {
			return err
		}
		info.Questions, info.Question = len(open), shownQuestion(open[0].Text)
	}
	return nil
}

// shownQuestion is a question as a lock screen shows it. The CLI hides secrets
// before it sends a text; another client may not have.
func shownQuestion(text string) string {
	return mention.Plain(media.Redact(text))
}

// describeAsk fills in the question a post asks: a question post (a
// standalone ask's decision, whose question follows), or a post whose
// template asked one.
func (s *Service) describeAsk(ctx context.Context, owner kernel.OwnerID, p *Post, info *EventInfo) error {
	info.Asks, info.OnlyAsks = p.Question, p.Question
	qs, err := s.store.ListQuestions(ctx, owner, p.ThreadID)
	if err != nil {
		return err
	}
	for _, q := range qs {
		if q.PostID != p.ID || q.SessionID != p.SessionID {
			continue
		}
		if q.RetryID == "post:"+p.RetryID || q.Ordinal == 0 && q.CreatedAt.Sub(p.CreatedAt) <= PostGrace {
			info.Asks, info.Waiting, info.Review = true, q.Waiting, q.Review
		}
		if q.Ordinal > 0 {
			// Questions sent with the post: their one event notifies for it.
			info.Asks = true
			info.Questions++
		}
	}
	return nil
}

// One event speaks for the group. Even if its first question has closed,
// notify for the others that still need an answer: it returns those.
func (s *Service) sentWith(ctx context.Context, q *Question) ([]Question, error) {
	qs, err := s.store.ListPostQuestions(ctx, q.Owner, q.PostID)
	var open []Question
	for i := range qs {
		if qs[i].Ordinal > 0 && qs[i].SessionID == q.SessionID && qs[i].Open() {
			open = append(open, qs[i])
		}
	}
	if err == nil && len(open) == 0 {
		return nil, kernel.NotFound("the questions are closed")
	}
	return open, err
}

// MachineName is what the owner calls one of their computers.
func (s *Service) MachineName(ctx context.Context, owner kernel.OwnerID, id string) (string, error) {
	return s.sessions.MachineName(ctx, owner, id)
}

// describeRequester is who asked to read or publish an artifact.
func (s *Service) describeRequester(ctx context.Context, e eventlogdomain.Event) (EventInfo, error) {
	as, err := s.sessions.Session(ctx, e.Owner, e.SessionID)
	if err != nil {
		return EventInfo{}, err
	}
	if e.Kind == eventlogdomain.EventAccessRequested {
		v := permissiondomain.Viewer{Owner: e.Owner, MachineID: as.MachineID, SessionID: e.SessionID}
		req, err := s.perms.RequestState(ctx, v, e.RefID)
		if err != nil {
			return EventInfo{}, err
		}
		if req.Status != permissiondomain.OpenWaiting {
			return EventInfo{}, kernel.NotFound("the access request is closed")
		}
	}
	machine, err := s.sessions.MachineName(ctx, e.Owner, as.MachineID)
	return EventInfo{ThreadID: e.ThreadID, Agent: accessdomain.AgentLabel(as.Agent), Machine: machine}, err
}

// sessionLabel is an agent session's display name and its machine's name.
func (s *Service) sessionLabel(ctx context.Context, owner kernel.OwnerID, id string) (agent, machine string, err error) {
	as, err := s.sessions.Session(ctx, owner, id)
	if err != nil {
		return "", "", err
	}
	machine, err = s.sessions.MachineName(ctx, owner, as.MachineID)
	return accessdomain.AgentLabel(as.Agent), machine, err
}
