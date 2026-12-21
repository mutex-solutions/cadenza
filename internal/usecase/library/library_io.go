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
	// NeedsYou keeps artifacts waiting for you: open questions, and (as they
	// arrive) approvals and access and publish requests.
	NeedsYou bool `json:"need,omitempty"`
	// Starred keeps your starred artifacts.
	Starred bool `json:"star,omitempty"`
	// Who is all, yours, agents or shared.
	Who string `json:"who,omitempty"`
	// Machine keeps one machine's artifacts (Where).
	Machine string `json:"machine,omitempty"`
	// Session keeps one agent session's artifacts.
	Session string `json:"session,omitempty"`
	// Also is a comma-separated list of public, readable, approved and archived (archived artifacts only).
	Also string `json:"also,omitempty"`
	// Archived includes archived artifacts.
	Archived bool `json:"archived,omitempty"`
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
}

// Item is one artifact in the library.
type Item struct {
	ThreadSummary
	MachineID string `json:"machine_id,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Repo      string `json:"repo,omitempty"`
	Author    string `json:"author"`
	Starred   bool   `json:"starred,omitempty"`
	NeedsYou  bool   `json:"needs_you,omitempty"`
	// SharedURL opens an accepted copy shared with you.
	SharedURL string `json:"shared_url,omitempty"`
	// Groups are this item's group keys for each Group by choice.
	// Starred items also sit in Starred at the top, whatever the choice.
	Groups GroupKeys `json:"groups"`
	RowExtras
}

// RowExtras are what a row says about the artifact itself; each is left out
// when there is nothing to say.
type RowExtras struct {
	QuestionOnly  *bool         `json:"question_only,omitempty"`
	Template      string        `json:"template,omitempty"`
	Files         *RowFiles     `json:"files,omitempty"`
	CanvasVersion *int          `json:"canvas_version,omitempty"`
	Access        *RowAccess    `json:"access,omitempty"`
	Public        bool          `json:"public,omitempty"`
	PublishedBy   *RowPublished `json:"published_by,omitempty"`
	ThumbURL      string        `json:"thumb_url,omitempty"`
	WantsRead     string        `json:"wants_read,omitempty"`
	WantsPublish  string        `json:"wants_publish,omitempty"`
	WantsOK       bool          `json:"wants_ok,omitempty"`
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
}

// RowPublished is the agent that sent a live copy, and when (Unix ms).
type RowPublished struct {
	Agent string `json:"agent"`
	At    int64  `json:"at"`
}

// GroupKeys are an item's group keys. Machine is "yours", "shared" or
// "m:<machine id>"; Author is "yours", "agents" or "shared". Group by None
// needs no key.
type GroupKeys struct {
	Machine string `json:"machine"`
	Author  string `json:"author"`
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
	// Machines are the Group by Machine groups in their fixed order:
	// yours, each machine in the order it was paired, shared with you.
	Machines []GroupCount `json:"machines"`
	// Authors are the Group by Author groups: yours, agents, shared.
	Authors []GroupCount `json:"authors"`
}

// GroupCount is one group's heading. Groups with no artifacts at
// all are left out.
type GroupCount struct {
	Key  string `json:"key"`
	Name string `json:"name,omitempty"` // the machine's name
	// Total is the group's artifacts; Matching those the filter keeps;
	// NeedsYou those of Matching that need you.
	Total    int `json:"total"`
	Matching int `json:"matching"`
	NeedsYou int `json:"needs_you"`
}
