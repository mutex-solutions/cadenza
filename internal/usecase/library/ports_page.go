package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Pages reads the library and inbox a page at a time. The library page and
// the counts apply the same filter, but they are separate statements outside
// any transaction: a write between them can make them differ by that write
// (a count one off the rows shown). The events after the page's as_of carry
// that write, so the client's view settles; no lock is held for it.
type Pages interface {
	// InboxQuestions reads the text and first answer sequence for a page of question IDs.
	InboxQuestions(ctx context.Context, owner kernel.OwnerID, ids []string) (map[string]InboxQuestion, error)
	// LibraryPage returns up to q.Limit rows after q.After that match
	// q.Filter, newest change first (updated_at, then id, both descending).
	LibraryPage(ctx context.Context, owner kernel.OwnerID, q PageQuery) ([]PageRow, error)
	// LibraryCounts counts the library per machine, client and author, with and
	// without the filter, in one read.
	LibraryCounts(ctx context.Context, owner kernel.OwnerID, f Filter) ([]CountRow, error)
	// LibraryAgents are the ids of the agents with work of their own in the
	// library that isn't archived, each once in byte order; none is not nil.
	LibraryAgents(ctx context.Context, owner kernel.OwnerID) ([]string, error)
	// LibrarySessionCounts counts the agents' unstarred artifacts of each
	// session in ids, in one read, in the order of the ids. Of the filter only
	// Archived and Now apply. A session with none is left out.
	LibrarySessionCounts(ctx context.Context, owner kernel.OwnerID, ids []string, f Filter) ([]SessionCount, error)
	// LibraryFound reads the places inside owned and invited rows that
	// hold a word starting with at least one of words, in each artifact's
	// reading order; a long place comes as several parts. Artifacts with none
	// are missing from the map.
	LibraryFound(ctx context.Context, owner kernel.OwnerID, ids, words []string, originals ...OriginalKey) (map[string][]FoundPart, error)
	// SearchBehind tells whether the owner has artifacts whose text is not
	// read for search yet (after an upgrade or an import).
	SearchBehind(ctx context.Context, owner kernel.OwnerID) (bool, error)
	// LibraryPlaces lists the owner's machines, agents and repos.
	LibraryPlaces(ctx context.Context, owner kernel.OwnerID) (librarydomain.Places, error)
	// SharedAgents are the agents that made the artifacts other people opened
	// to person, each once.
	SharedAgents(ctx context.Context, person kernel.OwnerID) ([]string, error)
	// LibraryRowFacts reads one page in one statement. For invited rows,
	// read only attachments and open questions, never the owner's settings.
	LibraryRowFacts(ctx context.Context, owner kernel.OwnerID, ids []string, now time.Time, originals ...OriginalKey) (map[string]RowFacts, error)
}

// Grantee is who a grant is for: an agent session (Agent is its agent id)
// or every session on a machine (Machine is its name).
type Grantee struct {
	Agent   string
	Machine string
}

// RowFacts are what a library row says about one artifact beyond its
// thread, as the store reads them.
type RowFacts struct {
	// Template is the template of the latest post's first templated attachment.
	// TemplateTitle is the title it had when the post was made.
	Template, TemplateTitle string
	// Files are the latest post's files, in order.
	Files []media.FileRef
	// Rule, RuleMachine and Hidden are the owner's Who can read this choice
	// (RuleMachine is the machine's name); Level is the owner's access level.
	Rule        string
	RuleMachine string
	Hidden      bool
	Level       int
	// Grants are who was given access, oldest first.
	Grants []Grantee
	// Public is set while anybody can open a public page of it; PublicUntil
	// is when the last of them ends, zero for never.
	Public      bool
	PublicUntil time.Time
	// PublishedBy and PublishedAt are the agent that last made an open page.
	PublishedBy string
	PublishedAt time.Time
	// WantsRead and WantsPublish are the agents with an open request to read
	// it or to publish it.
	WantsRead    string
	WantsPublish string
	// WantsOK is set while a review of it waits for the owner's verdict.
	WantsOK bool
	// ArchivedBy and ArchivedAt are the agent that archived it.
	ArchivedBy string
	ArchivedAt time.Time
	// AskedBy is the agent whose review waits, else whose question does.
	AskedBy string
	// SharedWith is how many people it is opened to that can open it now.
	SharedWith int
	// Invited is how many invitations to it its owner sees waiting.
	Invited int
	// Links is how many of its share links still let somebody new in.
	Links int
	// Sent is how many copies of it went to people and still stand.
	Sent int
}

// Stars are the owner's marks on artifacts.
type Stars interface {
	// AddStar stars an artifact; false when it was starred already.
	AddStar(ctx context.Context, owner kernel.OwnerID, artifactID string, at time.Time) (bool, error)
	// RemoveStar removes a star; false when there was none.
	RemoveStar(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error)
}

// FoundPart is a place inside an artifact that a search matched: a version's
// text or one page of it, a question, what the owner wrote, or the agent's
// reply to that (librarydomain.Found*).
type FoundPart struct {
	Kind      string
	Ref       string // the post, question or reply
	PageID    string
	PageTitle string
	// Matches says, per search word, whether this place has it.
	Matches []bool
}
