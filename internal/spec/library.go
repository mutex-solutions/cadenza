package spec

// LibraryQuery is the query string of GET /api/v1/library: one page of the
// owner's library, narrowed by the filter line and the search box.
// Every field is optional; together they must all hold.
type LibraryQuery struct {
	// Cursor is the previous page's next; empty for the first page.
	Cursor string `json:"cursor,omitempty"`
	// Limit is the page size, 1 to 200; 50 when unset.
	Limit int `json:"limit,omitempty"`
	// Q searches titles, block names, the text inside artifacts (the newest
	// version, questions, your answers and comments, agents' replies),
	// agents, machines and repos. Every word must match: a word of the title,
	// block names or text that starts with it, or part of the agent, machine
	// or repo name. A word without accents also finds the accented one.
	Q string `json:"q,omitempty"`
	// NeedsYou keeps artifacts waiting for you: open questions,
	// mention decisions and access requests.
	NeedsYou bool `json:"need,omitempty"`
	// Starred keeps your starred artifacts.
	Starred bool `json:"star,omitempty"`
	// Who is all, yours, agents or shared.
	Who string `json:"who,omitempty"`
	// Machine keeps one machine's artifacts (Where).
	Machine string `json:"machine,omitempty"`
	// Session keeps one agent session's artifacts.
	Session string `json:"session,omitempty"`
	// Agent keeps one agent's own work, by its id: claude-code. A server whose
	// counts have no agents ignores it.
	Agent string `json:"agent,omitempty"`
	// Also is a comma-separated list of only_you, public, readable, approved
	// and archived (archived artifacts only).
	Also string `json:"also,omitempty"`
	// Archived includes archived artifacts.
	Archived bool `json:"archived,omitempty"`
	// Sessions also counts the whole of each agent session on the page.
	Sessions bool `json:"sessions,omitempty"`
	// Originals also lists other people's artifacts that you may open, with
	// your role and whose they are, and counts them with shared. Without it
	// only copies are in shared, as before v0.3.10.
	Originals bool `json:"originals,omitempty"`
}

// Values of LibraryQuery.Who and .Also.
const (
	WhoAll       = "all"
	WhoYours     = "yours"
	WhoAgents    = "agents"
	WhoShared    = "shared"
	AlsoOnlyYou  = "only_you" // nobody else can open it: no person, no agent, no public page, no copy
	AlsoPublic   = "public"   // has a public page anybody can open
	AlsoReadable = "readable" // agents can read it beyond the level: a grant or a wider rule
	AlsoApproved = "approved" // you approved it
	AlsoArchived = "archived" // you or an agent archived it; only archived artifacts
)

// LibraryPage is one page of the library, newest change first.
type LibraryPage struct {
	Items []LibraryItem `json:"items"`
	// Next is the cursor of the following page; empty on the last one.
	Next string `json:"next,omitempty"`
	// Counts come with the first page only: they cover the whole library,
	// not just what was loaded.
	Counts *LibraryCounts `json:"counts,omitempty"`
	// AsOf is the last event the first page includes. Pages are stable:
	// an artifact that changes later moves above the cursor and is not
	// repeated; follow the events after AsOf to show it.
	AsOf int64 `json:"as_of"`
	// StillReading comes with the first page of a search while the server
	// still reads older artifacts, after an upgrade or an import: text in
	// those is not found yet, their titles are.
	StillReading bool `json:"still_reading,omitempty"`
	// Sessions are the counts of the agent sessions with a row on this page,
	// when the query asks for them.
	Sessions []LibrarySessionCount `json:"sessions,omitempty"`
}

// LibrarySessionCount counts one agent session's artifacts, whatever the
// filter keeps. Starred ones are left out: they show under Starred.
type LibrarySessionCount struct {
	ID    string `json:"id"`
	Total int    `json:"total"`
	// Unread changed since you opened them; NeedsYou wait for you.
	Unread   int `json:"unread"`
	NeedsYou int `json:"needs_you"`
}

// LibraryItem is one artifact in the library.
type LibraryItem struct {
	ThreadSummary
	MachineID string `json:"machine_id,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	// ClientID and ClientName are the phone or browser you added one of your
	// own artifacts from, as Settings lists it; empty when it isn't known.
	ClientID   string `json:"client_id,omitempty"`
	ClientName string `json:"client_name,omitempty"`
	Repo       string `json:"repo,omitempty"`
	Author     string `json:"author"`
	Starred    bool   `json:"starred,omitempty"`
	NeedsYou   bool   `json:"needs_you,omitempty"`
	// ReviewMentions is set only for the owner while a mention awaits a decision.
	ReviewMentions bool `json:"review_mentions,omitempty"`
	// SharedURL opens an accepted copy shared with you.
	SharedURL string `json:"shared_url,omitempty"`
	// Role is edit or view on somebody else's artifact, which opens by its id
	// like your own; From is whose it is. A copy you were sent has From alone:
	// who sent it.
	Role string           `json:"role,omitempty"`
	From *LibrarySharedBy `json:"from,omitempty"`
	// Groups are this item's group keys for each Group by choice.
	// Starred items also sit in Starred at the top, whatever the choice.
	Groups LibraryGroups `json:"groups"`
	// Found is where a search found its words inside the artifact; left out
	// without a search, and when the title has every word.
	Found *LibraryFound `json:"found,omitempty"`
	LibraryRowExtras
}

// LibrarySharedBy is whose artifact a library row is, or who sent the copy.
type LibrarySharedBy struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
	Name   string `json:"name"`
}

// LibraryFound is the place inside an artifact that a search matched.
type LibraryFound struct {
	// In is text (the newest version), question, answer (what you wrote) or
	// reply (the agent's reply to it).
	In string `json:"in"`
	// Post is the version the text is in.
	Post string `json:"post,omitempty"`
	// Page and PageTitle name the page, when the version has pages.
	Page      string `json:"page,omitempty"`
	PageTitle string `json:"page_title,omitempty"`
}

// Values of LibraryFound.In.
const (
	FoundText     = "text"
	FoundQuestion = "question"
	FoundAnswer   = "answer"
	FoundReply    = "reply"
)

// LibraryRowExtras are what a library row says about the artifact itself
// (the kind line, thumbnail, access line and flags); each is left out when
// there is nothing to say.
type LibraryRowExtras struct {
	QuestionOnly *bool `json:"question_only,omitempty"`
	// QuestionPosts are how many of its posts only ask you something; the others are its versions.
	QuestionPosts int `json:"question_posts,omitempty"`
	// Template is the template of the latest post, e.g. ui-change.
	Template string `json:"template,omitempty"`
	// TemplateTitle is the title that template of your own had when the post was made.
	TemplateTitle string `json:"template_title,omitempty"`
	// Files sums up an upload's files, or the files an agent posted as they are.
	Files *LibraryRowFiles `json:"files,omitempty"`
	// CanvasVersion is a canvas's published version; 0 while unpublished.
	CanvasVersion *int `json:"canvas_version,omitempty"`
	// Access is who can read one of your own artifacts.
	Access *LibraryRowAccess `json:"access,omitempty"`
	// Public is set while anybody can open a public page of it: not one that is switched off, has ended or was taken down.
	Public bool `json:"public,omitempty"`
	// PublicUntil is when the last open page ends (Unix ms); absent while one has no end.
	PublicUntil int64 `json:"public_until,omitempty"`
	// PublishedBy is the agent that made the latest open page, and when.
	PublishedBy *LibraryRowPublished `json:"published_by,omitempty"`
	// ThumbURL is a signed link to the first image of an upload or of a post of plain files.
	ThumbURL string `json:"thumb_url,omitempty"`
	// WantsRead and WantsPublish are the agents (agent ids) with an open
	// request to read it or to publish it.
	WantsRead    string `json:"wants_read,omitempty"`
	WantsPublish string `json:"wants_publish,omitempty"`
	// WantsOK is set while a review of it waits for your verdict.
	WantsOK bool `json:"wants_ok,omitempty"`
	// ArchivedBy is set while the artifact is archived and an agent did it.
	ArchivedBy *ArchivedBy `json:"archived_by,omitempty"`
	// AskedBy is the agent (its id) whose review waits, else the one whose
	// question does: not always the agent that made it.
	AskedBy string `json:"asked_by,omitempty"`
	// SharedWith is how many people you opened it to: those who can open it now.
	SharedWith int `json:"shared_with,omitempty"`
	// Invited is how many more you invited who haven't accepted yet.
	Invited int `json:"invited,omitempty"`
	// Links is how many of your share links to it still let somebody new in.
	Links int `json:"links,omitempty"`
	// Sent is how many copies of it you sent to people that still stand.
	Sent int `json:"sent,omitempty"`
}

// LibraryRowFiles sums up an upload: how many files, the first one's
// extension (no dot) and type, and the total size in bytes.
type LibraryRowFiles struct {
	Count int    `json:"count"`
	Ext   string `json:"ext"`
	Type  string `json:"type"`
	Size  int64  `json:"size"`
	Meta  string `json:"meta,omitempty"`
}

// LibraryRowAccess is who can read one of your artifacts: only_you without
// grants while it is unpublished. Mode is only_you
// (hidden, Only you, or your own work below Everything), all (All agents,
// or the level reaches it), machine (agents on Machine: a machine rule, or
// the Same computer level), creator (the Own work level: only the agent that
// made it). Grants counts explicit grants; FirstGrant names the
// oldest one (a machine or an agent).
type LibraryRowAccess struct {
	Mode       string `json:"mode"`
	Machine    string `json:"machine,omitempty"`
	Grants     int    `json:"grants"`
	FirstGrant string `json:"first_grant,omitempty"`
	// TitleOnly tells your own listed work from what is hidden, when no agent reads it.
	TitleOnly *bool `json:"title_only,omitempty"`
	// Usual is whether this is what it would be if nobody had chosen: what the
	// level gives, or your own work that only you read.
	Usual *bool `json:"usual,omitempty"`
}

// LibraryRowPublished is the agent (its id) that made an open public page, and
// when (Unix ms).
type LibraryRowPublished struct {
	Agent string `json:"agent"`
	At    int64  `json:"at"`
}

// LibraryGroups are an item's group keys. Client is the client it came
// from: "m:<machine id>" for a CLI's agent work, "c:<client name>" for what
// you added from a phone or browser, "yours" when that isn't known, or
// "shared". Author is "yours", "agents" or "shared". Group by None needs no
// key.
type LibraryGroups struct {
	Client string `json:"client"`
	Author string `json:"author"`
}

// LibraryCounts make the filter line and the result line true for the
// whole library: "5 of 23", Needs you N, ★ N, and each group's heading.
type LibraryCounts struct {
	// Total is every artifact (archived ones only when asked for).
	Total int `json:"total"`
	// Matching is how many the filter and search keep.
	Matching int `json:"matching"`
	// NeedsYou and Starred count the whole library, for the chips.
	NeedsYou int `json:"needs_you"`
	Starred  int `json:"starred"`
	// Clients are the Group by Client groups in their fixed order: yours,
	// your phones and browsers by name, each machine in the order it was
	// paired, shared with you.
	Clients []LibraryGroupCount `json:"clients"`
	// Authors are the Group by Author groups: yours, agents, shared.
	Authors []LibraryGroupCount `json:"authors"`
	// Agents are the ids of the agents with work of their own that isn't
	// archived, whatever the filter keeps. A server that leaves them out can
	// filter neither by agent nor by only_you.
	Agents []string `json:"agents"`
}

// LibraryGroupCount is one group's heading. Groups with no artifacts at
// all are left out.
type LibraryGroupCount struct {
	Key  string `json:"key"`
	Name string `json:"name,omitempty"` // the client's name
	// Total is the group's artifacts; Matching those the filter keeps;
	// NeedsYou those of Matching that need you.
	Total    int `json:"total"`
	Matching int `json:"matching"`
	NeedsYou int `json:"needs_you"`
}

// Group keys.
const (
	GroupYours  = "yours"
	GroupAgents = "agents"
	GroupShared = "shared"
	// GroupMachinePrefix starts a machine's group key, before its id.
	GroupMachinePrefix = "m:"
	// GroupClientPrefix starts a phone's or browser's group key, before its
	// name: signing in again keeps the name, so its work stays in one group.
	GroupClientPrefix = "c:"
)

// EventStarChanged is a star added or removed; its thread is the artifact.
const EventStarChanged = "star.changed"
