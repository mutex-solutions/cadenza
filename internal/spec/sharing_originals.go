package spec

import "github.com/mutex-solutions/cadenza/internal/media"

// The same artifact for other people. Its owner opens it to a person with a
// role; the calls with GuardShared answer the owner and them.

// Roles on an artifact, beside RoleOwner.
const (
	RoleEdit = "edit"
	RoleView = "view"
)

// ArtifactSharing is who can see an artifact.
type ArtifactSharing struct {
	// AgentsOff is the invited caller's own switch, never another person's.
	AgentsOff bool `json:"agents_off,omitempty"`
	// Role is yours: owner, edit or view.
	Role   string       `json:"role"`
	Owner  Person       `json:"owner"`
	People []SharedWith `json:"people"`
	// Copies are the public pages and copies made of it; only its owner gets them.
	Copies []SentCopy `json:"copies"`
	// Links let people in; only its owner gets them, without the URLs.
	Links []ShareLink `json:"links"`
	// TakenDown says that an admin closed it to everybody but its owner after a
	// report; only the owner gets it. Nobody new can be let in then.
	TakenDown bool `json:"taken_down,omitempty"`
}

// SharedWith is one person on an artifact. An invited person gets those who
// can open it now, by name and role: without Person.id, CameBy, LinkID and At.
type SharedWith struct {
	// Person is left out for an address that was invited and has not accepted.
	Person *Person `json:"person,omitempty"`
	// To is the email address its owner invited; only the owner sees it.
	To   string `json:"to,omitempty"`
	Role string `json:"role"`
	// State is in, or invited, which only the owner sees.
	State string `json:"state"`
	// CameBy is handle, email or link; only the owner sees it.
	CameBy string `json:"came_by,omitempty"`
	// LinkID is the link they came by, or that was sent to To; only the owner
	// sees it.
	LinkID string `json:"link_id,omitempty"`
	// At is when they accepted, or were invited; only the owner sees it.
	At int64 `json:"at,omitempty"`
	// Closed says that they can't open it now, though they are in: their
	// account is suspended. Only the owner gets such a row.
	Closed bool `json:"closed,omitempty"`
	// TakenDown says that an admin took down the link that was sent to To after
	// a report: nobody can come in by it, though State is still invited.
	TakenDown bool `json:"taken_down,omitempty"`
}

// NoteText is the newest version of a note as Markdown.
type NoteText struct {
	ArtifactID string `json:"artifact_id"`
	// Version is what a save made from this text names.
	Version   int             `json:"version"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	Files     []media.FileRef `json:"files"`
	CreatedAt int64           `json:"created_at"`
}

// NoteSaveInput is a note's text as somebody who may edit it wrote it. The note
// keeps its name.
type NoteSaveInput struct {
	// SaveID identifies an invited writer’s save, visible only to that writer.
	SaveID string `json:"save_id,omitempty"`
	// BaseVersion is the version the text was made from (NoteText.Version). When
	// the note has another one by now nothing is stored, and the conflict's
	// reason is "stale".
	BaseVersion int    `json:"base_version"`
	Body        string `json:"body"`
	// Files are all files of the note after the save. New ones are uploaded to
	// your own account first, and are pictures.
	Files []media.FileRef `json:"files,omitempty"`
	// WrittenOn is the version these words were begun on, when lines in them took
	// the place of lines of a newer one: PostView.BaseVersion says it from then on.
	WrittenOn int `json:"written_on,omitempty"`
}

// NoteSaved is the version that holds the text: a new one, or the latest when
// it holds just that already.
type NoteSaved struct {
	ArtifactID string `json:"artifact_id"`
	PostID     string `json:"post_id"`
	Version    int    `json:"version"`
}

// TraceQuery is the query string of GET /api/v1/artifacts/{id}/trace.
type TraceQuery struct {
	// Before is the next of the page before; without it the newest lines.
	Before int64 `json:"before,omitempty"`
	// Limit is 1 to 200; 50 when unset.
	Limit int `json:"limit,omitempty"`
}

// Trace is what was done on an artifact, newest first. It never holds a text,
// a link or an email.
type Trace struct {
	Lines []TraceLine `json:"lines"`
	Next  int64       `json:"next,omitempty"`
}

// TraceLine is one thing somebody did.
type TraceLine struct {
	Seq int64 `json:"seq"`
	At  int64 `json:"at"`
	// ByKind is person, agent or server.
	ByKind string `json:"by_kind"`
	// Person did it, or it is their agent.
	Person *Person `json:"person,omitempty"`
	Agent  string  `json:"agent,omitempty"`
	// Action is a word such as version, put_back, answered, approved,
	// commented or page_made. Expect new ones.
	Action string `json:"action"`
	// Change says how, for page_changed, copy_changed and link_changed: off, on,
	// reset (another link), renamed or ends; left out when more than one of them
	// changed, and on lines from before it was kept. For page_told it is email
	// when they were told at an address. Expect new ones.
	Change string `json:"change,omitempty"`
	// SubjectKind (post, question, reply, copy, person, grant or link) and SubjectID
	// name what it is about, beside the artifact.
	SubjectKind string `json:"subject_kind,omitempty"`
	SubjectID   string `json:"subject_id,omitempty"`
	Version     int    `json:"version,omitempty"`
	Question    int    `json:"question,omitempty"`
	// About is the person a line with subject_kind person is about; LinkID is
	// the link they came by, or for page_told the page.
	About  *Person `json:"about,omitempty"`
	LinkID string  `json:"link_id,omitempty"`
	// RoleFrom and RoleTo are their role before and after.
	RoleFrom string `json:"role_from,omitempty"`
	RoleTo   string `json:"role_to,omitempty"`
}

// FirstShare is how much of an artifact somebody sees who is let in, for the
// words before its first share.
type FirstShare struct {
	// Versions are counted as the apps' tabs do, without the posts that are
	// only a question.
	Versions int `json:"versions"`
	// Files are the different files its versions and replies show. With check
	// unfinished there may be more.
	Files int `json:"files"`
	// Comments are without answers and verdicts.
	Comments int `json:"comments"`
	// Pages are those of the latest version, 0 without pages.
	Pages int         `json:"pages"`
	Check SecretCheck `json:"check"`
}

// SecretCheck is what looking for passwords and keys came to: in the title, the
// versions from the newest to the oldest, and the replies and questions people
// will see. It never holds what was found, and forbids nothing.
type SecretCheck struct {
	// State is clean, found, or unfinished when the time was over or file
	// storage did not answer. Expect new ones.
	State string `json:"state"`
	// Version is the one it stopped at, found or unfinished, by its seq; left
	// out for what is in no version.
	Version int `json:"version,omitempty"`
	// Number is version as the apps' tabs count it. Left out without one and
	// for a post that is only a question.
	Number int `json:"number,omitempty"`
	// Kind is what the find looks like: private-key, api-key, assignment (as in
	// password=…), secret-file and so on. Expect new ones.
	Kind string `json:"kind,omitempty"`
	// Where is text or file, of a version; draft: written in a note since its
	// newest version; title: the artifact's now; reply: a comment or an agent's
	// reply, with its files, or the words it finished with; question: with its
	// answers. Expect new ones.
	Where string `json:"where,omitempty"`
}

// SharedCommentInput is plain text on the current version, never a verdict.
type SharedCommentInput struct {
	Text string `json:"text"`
}

// SharedCommentOutput identifies the comment, not the receiving session.
type SharedCommentOutput struct {
	// Comments by an agent share nothing. Older servers omit mentions.
	Mentions *[]MentionResult `json:"mentions,omitempty"`
	ReplyID  string           `json:"reply"`
}

// SharedNoteInput replaces only the text. An absent body must not clear it.
type SharedNoteInput struct {
	BaseVersion int     `json:"base_version"`
	Body        *string `json:"body"`
}

// MemberAgentsInput changes whether my agents can ask to open this artifact.
type MemberAgentsInput struct {
	On bool `json:"on"`
}

// OriginalEndpoints are the calls for an artifact shared as itself. They are
// part of Endpoints.
var OriginalEndpoints = []Endpoint{
	{Name: "sharing", Method: "GET", Path: "/api/v1/artifacts/{id}/sharing", Auth: AuthOwner, Guard: GuardShared, Role: RoleView,
		Summary: "Who can see an artifact and with what role; its owner also gets who was invited, and the pages and copies made of it.", Output: ArtifactSharing{}},
	{Name: "shared-comment", Method: "POST", Path: "/api/v1/shared-artifacts/{id}/comments", Auth: AuthSession, Guard: GuardShared, Role: RoleEdit, Agent: true,
		Summary: "Comment on a note or shared work you can edit. Mentions share nothing.", Input: SharedCommentInput{}, Output: SharedCommentOutput{}},
	{Name: "shared-note-save", Method: "POST", Path: "/api/v1/shared-artifacts/{id}/note", Auth: AuthSession, Guard: GuardShared, Role: RoleEdit, Agent: true,
		Summary: "Save the whole text of a note you can edit, using the version from open. Keeps pictures. Mentions share nothing.", Input: SharedNoteInput{}, Output: NoteSaved{}},
	{Name: "member-agents-set", Method: "POST", Path: "/api/v1/shared-artifacts/{id}/agents", Auth: AuthOwner, Guard: GuardShared, Role: RoleView,
		Summary: "Let your agents open this shared artifact under your access rules, or keep them out.", Input: MemberAgentsInput{}},
	{Name: "member-file", Method: "GET", Path: "/api/v1/artifacts/{id}/files/{sha256}", Auth: AuthAny, Guard: GuardShared, Role: RoleView,
		Summary: "Get a signed download link for a file one of the artifact's versions or replies shows. Agents get only files of versions they may read.",
		Query:   FileQuery{}, Output: FileURL{}},
	{Name: "note-text", Method: "GET", Path: "/api/v1/artifacts/{id}/note", Auth: AuthOwner, Guard: GuardShared, Role: RoleView,
		Summary: "The newest version of a note as Markdown, never its draft.", Output: NoteText{}},
	{Name: "drawing-new", Method: "POST", Path: "/api/v1/artifacts/drawings", Auth: AuthOwner, Guard: GuardOwnerOnly, Summary: "Add a drawing as version 1.", Input: DrawingNewInput{}, Output: PublishOutput{}},
	{Name: "drawing-save", Method: "POST", Path: "/api/v1/artifacts/{id}/drawing", Auth: AuthOwner, Guard: GuardShared, Role: RoleEdit, Summary: "Save the next version of a drawing.", Input: DrawingSaveInput{}, Output: NoteSaved{}},
	{Name: "drawing-pictures", Method: "POST", Path: "/api/v1/artifacts/{id}/drawing/pictures", Auth: AuthOwner, Guard: GuardShared, Role: RoleEdit, Summary: "Add missing pictures to a drawing version once.", Input: DrawingPicturesInput{}},
	{Name: "draw", Method: "POST", Path: "/api/v1/artifacts/{id}/draw", Auth: AuthSession, Guard: GuardArtifact, Agent: true, Summary: "Add, set or remove shapes using the ids and version from open.", Input: DrawInput{}, Output: NoteSaved{}},
	{Name: "note-save", Method: "POST", Path: "/api/v1/artifacts/{id}/note", Auth: AuthOwner, Guard: GuardShared, Role: RoleEdit,
		Summary: "Save a note you can edit as its next version, which carries your name. Send Cadenza-App-Shows: authors. The owner's app saves with draft-save.",
		Input:   NoteSaveInput{}, Output: NoteSaved{}},
	{Name: "artifact-people", Method: "GET", Path: "/api/v1/artifacts/{id}/people", Auth: AuthSession, Guard: GuardArtifact, Agent: true,
		Summary: "Handles and roles on one artifact you can open. Not a directory.", Output: ArtifactPeople{}},
	{Name: "trace", Method: "GET", Path: "/api/v1/artifacts/{id}/trace", Auth: AuthAny, Guard: GuardArtifact, Agent: true,
		Summary: "Who did what on an artifact you can open, newest first. Pass next as before for older lines.",
		Query:   TraceQuery{}, Output: Trace{}},
	{Name: "first-share", Method: "GET", Path: "/api/v1/artifacts/{id}/first-share", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Before you first share one of your artifacts: how many versions, files, comments and pages people will see, and the first version that seems to hold a password or key.",
		Output:  FirstShare{}},
}

func init() { Endpoints = append(Endpoints, OriginalEndpoints...) }
