package sharing

import (
	"context"
	"math"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The same artifact for other people: who may open it, and the trace of what
// was done on it. A copy is something else: it is frozen, and made to go.

// SharePerson is where one person stands with somebody else's artifact.
type SharePerson struct {
	AgentsOff  bool
	Owner      kernel.OwnerID
	ArtifactID string
	Person     kernel.OwnerID
	Role       string // librarydomain.RoleEdit or RoleView
	State      string // librarydomain.Share*
	CameBy     string // Came*
	// LinkID is the link they came by, or that was mailed to them.
	LinkID string
	// SentToSealed is the address an invitation went to, sealed with the
	// server's key; "" for one sent to a handle, and for a link.
	SentToSealed string
	// EndsAt is the end of the invitation the row stands for; zero for never. A
	// link that was mailed to somebody invited by handle has its own.
	EndsAt time.Time
	// OwnerSet says that the owner chose Role for somebody on the artifact: it
	// holds whatever link they open later, until the owner gives it anew.
	OwnerSet  bool
	CreatedAt time.Time
	// AcceptedAt is when they came in. On a row that says declined or removed it
	// is when they said no; zero there when they never did.
	AcceptedAt time.Time
	// Closed is set by ListSharePeople: they are suspended, or one of the two
	// blocked the other, so whatever State says they can't open it now.
	Closed bool
}

// The ways a person comes to an artifact.
const (
	CameByHandle = "handle"
	CameByEmail  = "email"
	CameByLink   = "link"
)

// OriginalsRepo stores who may open an artifact, and reads its trace.
type OriginalsRepo interface {
	library.MemberRequests
	library.Traces
	GiveRepo
	// SaveSharePerson stores where the owner, or a link of theirs, puts a
	// person; there is one row for each person and artifact. A row that says
	// removed stays so when a link writes it (CameBy): only giving by name
	// brings somebody back.
	SaveSharePerson(ctx context.Context, p SharePerson) error
	// ListSharePeople lists everybody with a row, removed ones too, the first
	// invited first.
	ListSharePeople(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]SharePerson, error)
	// OthersCanEdit reports whether anybody else can edit the artifact, or could
	// by accepting an invitation that has not ended.
	OthersCanEdit(ctx context.Context, owner kernel.OwnerID, artifactID string, now time.Time) (bool, error)
	// AcceptShareInvite lets in a person who was invited by name or by email;
	// false when nothing waits for them any more: they were removed meanwhile,
	// or the invitation ended.
	AcceptShareInvite(ctx context.Context, owner kernel.OwnerID, artifactID string, person kernel.OwnerID, at time.Time) (bool, error)
	// ListSharedWith lists the person's rows on everything of the owner's, by
	// artifact.
	ListSharedWith(ctx context.Context, owner, person kernel.OwnerID) ([]SharePerson, error)
	SetShareState(ctx context.Context, p SharePerson, state string) error
	// ListSharedByOwner lists who is in, or invited to, anything of the owner's.
	ListSharedByOwner(ctx context.Context, owner kernel.OwnerID) ([]SharePerson, error)
	// TakeDownArtifact closes the artifact to everybody but its owner, a
	// deleted one too; false when it was down already or is gone for good.
	TakeDownArtifact(ctx context.Context, owner kernel.OwnerID, artifactID string, at time.Time) (bool, error)
	// CloseHeldPages removes the public pages and the copies by link of the
	// artifact that this server holds for its owner, and returns their ids.
	CloseHeldPages(ctx context.Context, owner kernel.OwnerID, artifactID string, at time.Time) ([]string, error)
	// ArtifactDown reports whether an admin took the artifact down; a NotFound
	// error if it is gone.
	ArtifactDown(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error)
	// ListTrace lists up to limit lines numbered below before, newest first.
	ListTrace(ctx context.Context, owner kernel.OwnerID, artifactID string, before int64, limit int) ([]library.TraceLine, error)
	// ListAgentTrace omits dropped requests before paging: a dropped request
	// could confirm an otherwise unknown name.
	ListAgentTrace(ctx context.Context, owner kernel.OwnerID, id string, before int64, limit int) ([]library.TraceLine, error)
}

// ArtifactSharing is who can see an artifact.
type ArtifactSharing struct {
	AgentsOff bool
	// Role is the caller's own.
	Role   string
	Owner  Person
	People []SharedWith
	// Copies are the pages and copies made of it; only its owner sees them.
	Copies []SentCopy
	// Links let people in; only its owner sees them, without their addresses.
	Links []ShareLinkView
	// TakenDown says that an admin closed the artifact to everybody but its
	// owner after a report; only its owner sees it.
	TakenDown bool
}

// SharedWith is one person on an artifact.
type SharedWith struct {
	// Person is nil for an address that was invited and did not accept: it
	// would tell whether the address has an account.
	Person *Person
	// To is the address the owner invited, and LinkID the link it was sent; for
	// the owner only.
	To, LinkID string
	Role       string
	State      string
	// CameBy is for the owner only.
	CameBy string
	// At and Person.ID are for the owner only.
	At int64
	// Closed says that they can't open it now, though State is in: their
	// account is suspended. Only the owner gets such a row.
	Closed bool
	// TakenDown says that an admin took down the link To was sent, so nobody
	// can come in by it, though State is invited.
	TakenDown bool
}

// Sharing is who can see the artifact. Invited people see who else is in, with
// what role; the owner also sees who was invited, and how each came.
func (s *Service) Sharing(ctx context.Context, x library.Reach) (ArtifactSharing, error) {
	if x.Agent() {
		return ArtifactSharing{}, missingShare()
	}
	v, err := s.viewer(ctx, x.Caller())
	if err != nil {
		return ArtifactSharing{}, err
	}
	owner, err := s.person(ctx, x.Owner(), v)
	if err != nil {
		return ArtifactSharing{}, err
	}
	rows, err := s.d.Store.ListSharePeople(ctx, x.Owner(), x.ArtifactID())
	if err != nil {
		return ArtifactSharing{}, err
	}
	ids := make([]kernel.OwnerID, len(rows))
	for i := range rows {
		ids[i] = rows[i].Person
	}
	if err := v.load(ctx, s.d.Store, ids); err != nil {
		return ArtifactSharing{}, err
	}
	out := ArtifactSharing{Role: x.Role(), Owner: owner, People: []SharedWith{}, Copies: []SentCopy{}, Links: []ShareLinkView{}}
	for i := range rows {
		if rows[i].Person == x.Caller() && !x.Owned() {
			out.AgentsOff = rows[i].AgentsOff
		}
		with, shown, err := s.sharedWith(ctx, s.d.Store, &rows[i], v, x.Owned())
		if err != nil {
			return ArtifactSharing{}, err
		}
		if shown {
			out.People = append(out.People, with)
		}
	}
	if !x.Owned() {
		return out, nil
	}
	return s.ownerSharing(ctx, x, v, out)
}

// Only the owner gets links, pending email invitations and copies.
func (s *Service) ownerSharing(ctx context.Context, x library.Reach, v *viewer, out ArtifactSharing) (ArtifactSharing, error) {
	var err error
	if out.TakenDown, err = s.d.Store.ArtifactDown(ctx, x.Owner(), x.ArtifactID()); err != nil {
		return ArtifactSharing{}, err
	}
	if out.Links, err = s.shareLinks(ctx, x.Owner(), x.ArtifactID(), v); err != nil {
		return ArtifactSharing{}, err
	}
	mailed, err := s.d.Store.ListMailedLinks(ctx, x.Owner(), x.ArtifactID())
	if err != nil {
		return ArtifactSharing{}, err
	}
	for i := range mailed {
		if mailed[i].waits(s.d.Clock.Now()) {
			out.People = append(out.People, s.mailedWith(ctx, &mailed[i]))
		}
	}
	copies, err := s.Copies(ctx, x.Owner(), x.ArtifactID())
	out.Copies = copies.Copies
	return out, err
}

// sharedWith is one row as the owner or an invited person sees it, false for
// none. A decline still reads "invited": the owner is never told of it. An
// invited person gets the names and roles of who can open it now, not when
// they came or their account ids.
func (s *Service) sharedWith(ctx context.Context, r Repo, p *SharePerson, v *viewer, forOwner bool) (SharedWith, bool, error) {
	if !forOwner && p.Closed {
		return SharedWith{}, false, nil
	}
	if p.mailed() { // its link stands for it: mailedWith
		return SharedWith{}, false, nil
	}
	out := SharedWith{Role: p.Role, State: p.State, At: kernel.Millis(p.CreatedAt)}
	switch p.State {
	case librarydomain.ShareIn:
		// Closed is only for who is in: on an invitation it would tell the owner
		// that the person blocked them.
		out.At, out.Closed = kernel.Millis(p.AcceptedAt), p.Closed
	case librarydomain.ShareInvited, librarydomain.ShareDeclined:
		if !forOwner || s.over(p.EndsAt) {
			return SharedWith{}, false, nil
		}
		out.State = librarydomain.ShareInvited
	default:
		return SharedWith{}, false, nil
	}
	if forOwner {
		out.CameBy = p.CameBy
		// Not before they accept: the address would then tell whose it is.
		if p.State == librarydomain.ShareIn && p.LinkID != "" {
			out.LinkID, out.To = p.LinkID, s.addressOf(ctx, p.SentToSealed, p.LinkID)
		}
	} else {
		out.At = 0
	}
	if p.State != librarydomain.ShareIn && p.CameBy == CameByEmail {
		return out, true, nil
	}
	who, err := v.lookup(ctx, r, p.Person)
	if err != nil {
		return SharedWith{}, false, err
	}
	if !forOwner {
		who.ID = ""
	}
	out.Person = &who
	return out, true, nil
}

// over reports whether an end has passed; a zero time is never.
func (s *Service) over(end time.Time) bool { return !end.IsZero() && !s.d.Clock.Now().Before(end) }

// How many lines of the trace one call reads.
const (
	traceLimit    = 50
	maxTraceLimit = 200
)

// TracePage is a part of an artifact's trace, newest first.
type TracePage struct {
	Lines []TraceEntry
	// Next is the before of the following page, 0 on the last one.
	Next int64
}

// TraceEntry is one line of the trace as an app shows it.
type TraceEntry struct {
	Seq         int64
	At          int64
	ByKind      string
	Person      *Person // who, or whose agent
	Agent       string
	Action      string
	Change      string // librarydomain.How*, "" for no more than Action
	SubjectKind string
	SubjectID   string
	Version     int
	Question    int
	LinkID      string
	// About is the person the line is about, for SubjectPerson.
	About            *Person
	RoleFrom, RoleTo string
}

// Trace is what was done on one of the owner's artifacts: the newest lines, or
// with before those that came earlier. For anybody else, invited people too,
// the artifact is not found.
func (s *Service) Trace(ctx context.Context, c library.Caller, id string, before int64, limit int) (TracePage, error) {
	x, err := s.d.Artifacts.Resolve(ctx, c, id, librarydomain.RoleOwner)
	if err != nil {
		return TracePage{}, err
	}
	rows, next, err := traceRows(ctx, s.d.Store.ListTrace, x.Owner(), id, before, limit)
	if err != nil {
		return TracePage{}, err
	}
	out := TracePage{Lines: make([]TraceEntry, 0, len(rows)), Next: next}
	v, err := s.viewer(ctx, x.Caller())
	if err != nil {
		return TracePage{}, err
	}
	var ids []kernel.OwnerID
	for i := range rows {
		l := &rows[i]
		if id := tracePerson(l); id != "" {
			ids = append(ids, id)
		}
		if l.SubjectKind == librarydomain.SubjectPerson && l.SubjectID != "" {
			ids = append(ids, kernel.OwnerID(l.SubjectID))
		}
	}
	profiles, err := s.d.Store.Profiles(ctx, ids)
	if err != nil {
		return TracePage{}, err
	}
	people := make(map[kernel.OwnerID]*Person, len(profiles))
	for id, p := range profiles {
		who := v.person(p)
		people[id] = &who
	}
	for i := range rows {
		out.Lines = append(out.Lines, traceEntry(&rows[i], people))
	}
	return out, nil
}

func tracePerson(l *library.TraceLine) kernel.OwnerID {
	if l.By.Kind == librarydomain.ActorPerson {
		return kernel.OwnerID(l.By.ID)
	}
	return l.By.ForPerson
}

func traceEntry(l *library.TraceLine, people map[kernel.OwnerID]*Person) TraceEntry {
	e := TraceEntry{Seq: l.Seq, At: kernel.Millis(l.At), ByKind: l.By.Kind, Agent: l.Agent,
		SubjectKind: l.SubjectKind, SubjectID: l.SubjectID, Version: l.Version, Question: l.QuestionNo, LinkID: l.LinkID, RoleFrom: l.RoleFrom, RoleTo: l.RoleTo}
	e.Action, e.Change = librarydomain.ReadTraced(l.Action)
	e.Person = people[tracePerson(l)]
	if l.SubjectKind == librarydomain.SubjectPerson {
		e.About = people[kernel.OwnerID(l.SubjectID)]
	}
	if e.Action == librarydomain.TracePageTold && l.SubjectKind == librarydomain.SubjectPerson {
		// Telling somebody shows the owner no name and no account, only the
		// handle they typed. LinkID is the page.
		e.SubjectID = ""
		if e.About != nil {
			about := *e.About
			about.ID = ""
			if about.Handle != "" {
				about.Name = ""
			}
			e.About = &about
		}
	}
	return e
}

// endSharedBetween ends everything shared between two people when by blocks
// other, for good. On by's own artifacts other is removed, so no link lets
// them back in. On other's, by leaves: the trace says that, and where by had
// only been invited nothing, as for a decline.
func endSharedBetween(ctx context.Context, r Repo, rec *recorder, by, other kernel.OwnerID, now time.Time) error {
	out := func(owner, person kernel.OwnerID, to map[string]string, action string) error {
		rows, err := r.ListSharedWith(ctx, owner, person)
		if err != nil {
			return err
		}
		for _, p := range rows {
			state := to[p.State]
			if state == "" {
				continue
			}
			err := r.HoldArtifact(ctx, p.Owner, p.ArtifactID)
			if kernel.Is(err, kernel.KindNotFound) {
				continue // deleting it ended its sharing
			}
			if err != nil {
				return err
			}
			if err := r.SetShareState(ctx, p, state); err != nil {
				return err
			}
			if p.State == librarydomain.ShareIn {
				if err := closeMembership(ctx, r, rec, p, library.ByPerson(by), now); err != nil {
					return err
				}
			}
			if err := tellMember(ctx, rec, p, now); err != nil {
				return err
			}
			if p.State != librarydomain.ShareIn {
				continue
			}
			l := library.TraceLine{Owner: p.Owner, ArtifactID: p.ArtifactID, By: library.ByPerson(by), Action: action, RoleFrom: p.Role, At: now}
			if err := library.WriteTrace(ctx, r, l.About(librarydomain.SubjectPerson, string(p.Person))); err != nil {
				return err
			}
			if err := rec.add(ctx, p.Owner, sharingdomain.EventSharingChanged, p.ArtifactID, string(p.Person), now); err != nil {
				return err
			}
		}
		return nil
	}
	const removed = librarydomain.ShareRemoved
	if err := out(by, other, map[string]string{librarydomain.ShareIn: removed, librarydomain.ShareInvited: removed,
		librarydomain.ShareDeclined: removed, librarydomain.ShareLeft: removed}, librarydomain.TracePersonOut); err != nil {
		return err
	}
	return out(other, by, map[string]string{librarydomain.ShareIn: librarydomain.ShareLeft,
		librarydomain.ShareInvited: librarydomain.ShareDeclined}, librarydomain.TracePersonLeft)
}

type traceReader func(context.Context, kernel.OwnerID, string, int64, int) ([]library.TraceLine, error)

func traceRows(ctx context.Context, read traceReader, owner kernel.OwnerID, id string, before int64, limit int) ([]library.TraceLine, int64, error) {
	if before <= 0 {
		before = math.MaxInt64
	}
	if limit <= 0 {
		limit = traceLimit
	}
	limit = min(limit, maxTraceLimit)
	rows, err := read(ctx, owner, id, before, limit+1)
	if err != nil {
		return nil, 0, err
	}
	var next int64
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[limit-1].Seq
	}
	return rows, next, nil
}
