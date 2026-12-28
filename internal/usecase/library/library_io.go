package library

// Query is the query string of GET /api/v1/library: one page of the
// owner's library, narrowed by the filter line and the search box.
// Every field is optional; together they must all hold.
type Query struct {
	// Cursor is the previous page's next; empty for the first page.
	Cursor string `json:"cursor,omitempty"`
	// Limit is the page size, 1 to 200; 50 when unset.
	Limit int `json:"limit,omitempty"`
	// Q searches titles, block names, agents, machines and repos. Every word
	// must match: a word of the title or block names that starts with it, or
	// part of the agent, machine or repo name.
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
	// Agent keeps one agent's own work, by its id.
	Agent string `json:"agent,omitempty"`
	// Also is a comma-separated list of only_you, public, readable, approved and archived (archived artifacts only).
	Also string `json:"also,omitempty"`
	// Archived includes archived artifacts.
	Archived bool `json:"archived,omitempty"`
	// Sessions also counts the whole of each agent session on the page.
	Sessions bool `json:"sessions,omitempty"`
	// Originals also lists other people's artifacts that you may open.
	Originals bool `json:"originals,omitempty"`
}

// Page is one page of the library, newest change first.
type Page struct {
	Items []Item `json:"items"`
	// Next is the cursor of the following page; empty on the last one.
	Next string `json:"next,omitempty"`
	// Counts come with the first page only: they cover the whole library,
	// not just what was loaded.
	Counts *Counts `json:"counts,omitempty"`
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
	Sessions []SessionCount `json:"sessions,omitempty"`
}

// SessionCount counts one agent session's artifacts, whatever the filter
// keeps. Starred ones are left out: they show under Starred.
type SessionCount struct {
	ID    string `json:"id"`
	Total int    `json:"total"`
	// Unread changed since the owner opened them; NeedsYou wait for them.
	Unread   int `json:"unread"`
	NeedsYou int `json:"needs_you"`
}

// Item is one artifact in the library.
type Item struct {
	ThreadSummary
	MachineID string `json:"machine_id,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	// ClientID and ClientName are the phone or browser the owner added one of
	// their own artifacts from; empty when it isn't known.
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
	// Role and From are set for somebody else's artifact, From alone for a copy.
	Role string    `json:"role,omitempty"`
	From *SharedBy `json:"from,omitempty"`
	// Groups are this item's group keys for each Group by choice.
	// Starred items also sit in Starred at the top, whatever the choice.
	Groups GroupKeys `json:"groups"`
	// Found is where a search found its words when the title alone does not
	// show it.
	Found *Found `json:"found,omitempty"`
	RowExtras
}

// SharedBy is whose artifact a row is, when it is somebody else's, or who sent the copy.
type SharedBy struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
	Name   string `json:"name"`
}

// Found is the place inside an artifact a search matched.
type Found struct {
	In string `json:"in"` // librarydomain.Found*
	// Post is the version, for text.
	Post      string `json:"post,omitempty"`
	Page      string `json:"page,omitempty"`
	PageTitle string `json:"page_title,omitempty"`
}

// RowExtras are what a row says about the artifact itself; each is left out
// when there is nothing to say.
type RowExtras struct {
	QuestionPosts int           `json:"question_posts,omitempty"`
	QuestionOnly  *bool         `json:"question_only,omitempty"`
	Template      string        `json:"template,omitempty"`
	TemplateTitle string        `json:"template_title,omitempty"`
	Files         *RowFiles     `json:"files,omitempty"`
	CanvasVersion *int          `json:"canvas_version,omitempty"`
	Access        *RowAccess    `json:"access,omitempty"`
	Public        bool          `json:"public,omitempty"`
	PublicUntil   int64         `json:"public_until,omitempty"`
	PublishedBy   *RowPublished `json:"published_by,omitempty"`
	ThumbURL      string        `json:"thumb_url,omitempty"`
	WantsRead     string        `json:"wants_read,omitempty"`
	WantsPublish  string        `json:"wants_publish,omitempty"`
	WantsOK       bool          `json:"wants_ok,omitempty"`
	ArchivedBy    *ArchivedBy   `json:"archived_by,omitempty"`
	AskedBy       string        `json:"asked_by,omitempty"`
	SharedWith    int           `json:"shared_with,omitempty"`
	Invited       int           `json:"invited,omitempty"`
	Links         int           `json:"links,omitempty"`
	Sent          int           `json:"sent,omitempty"`
}

// RowFiles sums up an upload's files, or the files an agent posted as they
// are: how many, the first one's extension and type, and the total size.
type RowFiles struct {
	Count int    `json:"count"`
	Ext   string `json:"ext"`
	Type  string `json:"type"`
	Size  int64  `json:"size"`
	Meta  string `json:"meta,omitempty"`
}

// RowAccess is who can read one of your artifacts: only_you, level, all,
// machine (Machine names it) or creator (only the agent that made it), plus
// how many explicit grants there are and who got the first.
type RowAccess struct {
	Mode       string `json:"mode"`
	Machine    string `json:"machine,omitempty"`
	Grants     int    `json:"grants"`
	FirstGrant string `json:"first_grant,omitempty"`
	// TitleOnly tells your own listed work from what is hidden, when no agent reads it.
	TitleOnly *bool `json:"title_only,omitempty"`
	// Usual is whether this is what it would be if nobody had chosen.
	Usual *bool `json:"usual,omitempty"`
}

// RowPublished is the agent that sent a live copy, and when (Unix ms).
type RowPublished struct {
	Agent string `json:"agent"`
	At    int64  `json:"at"`
}

// GroupKeys are an item's group keys. Client is the client it came
// from: "m:<machine id>" for a CLI's agent work, "c:<client name>" for what
// the owner added from a phone or browser, "yours" when that isn't known, or
// "shared". Author is "yours", "agents" or "shared". Group by None needs no
// key.
type GroupKeys struct {
	Client string `json:"client"`
	Author string `json:"author"`
}

// Counts make the filter line and the result line true for the
// whole library: "5 of 23", Needs you N, ★ N, and each group's heading.
type Counts struct {
	// Total is every artifact (archived ones only when asked for).
	Total int `json:"total"`
	// Matching is how many the filter and search keep.
	Matching int `json:"matching"`
	// NeedsYou and Starred count the whole library, for the chips.
	NeedsYou int `json:"needs_you"`
	Starred  int `json:"starred"`
	// Clients are the Group by Client groups in their fixed order: yours,
	// the owner's phones and browsers by name, each machine in the order it
	// was paired, shared with you.
	Clients []GroupCount `json:"clients"`
	// Authors are the Group by Author groups: yours, agents, shared.
	Authors []GroupCount `json:"authors"`
	// Agents are the ids of the agents with work of their own that isn't
	// archived, whatever the filter keeps.
	Agents []string `json:"agents"`
}

// GroupCount is one group's heading. Groups with no artifacts at
// all are left out.
type GroupCount struct {
	Key  string `json:"key"`
	Name string `json:"name,omitempty"` // the client's name
	// Total is the group's artifacts; Matching those the filter keeps;
	// NeedsYou those of Matching that need you.
	Total    int `json:"total"`
	Matching int `json:"matching"`
	NeedsYou int `json:"needs_you"`
}
