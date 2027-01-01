package library

import (
	"github.com/mutex-solutions/cadenza/internal/media"
)

// MaxCanvasBody is the longest canvas body, in characters.
const MaxCanvasBody = 100000

// MaxDrafts is how many canvas drafts one owner may keep at once; the
// drafts list always holds all of them.
const MaxDrafts = 200

// UploadArtifactInput adds one or more files as one artifact. The
// files must be uploaded first (the upload call).
type UploadArtifactInput struct {
	// Title defaults to the first file's name.
	Title string          `json:"title,omitempty"`
	Files []media.FileRef `json:"files"`
	// RetryID makes the call safe to repeat: the same id returns the first
	// result.
	RetryID string `json:"retry_id,omitempty"`
	// Rule, MachineID and Hidden are who can read the upload from the moment
	// it exists, applied in the same transaction. An omitted Rule follows the
	// access level and Hidden is false.
	Rule      string `json:"rule,omitempty"`
	MachineID string `json:"machine_id,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
	// ClientID and ClientName are the phone or browser the upload came from;
	// the server sets them from who is signed in.
	ClientID   string `json:"-"`
	ClientName string `json:"-"`
	// unsaid: the app named no audience, and how new notes start decided.
	unsaid bool
	// ruleOnly: the app named a rule and not whether agents see the title.
	ruleOnly bool
}

// SayHidden sets what the app said about agents seeing that the artifact
// exists; nil when it said nothing.
func (in *UploadArtifactInput) SayHidden(hidden *bool) {
	in.ruleOnly = hidden == nil
	in.Hidden = hidden != nil && *hidden
}

// PublishOutput is the artifact and the version just published.
type PublishOutput struct {
	ArtifactID string `json:"artifact_id"`
	PostID     string `json:"post_id"`
	Version    int    `json:"version"`
	// Rule, MachineID and Hidden echo the audience in effect for an upload.
	Rule      string `json:"rule,omitempty"`
	MachineID string `json:"machine_id,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
}

// DraftInput saves a canvas draft. Without an id it starts a new
// draft: of a new canvas, or of the canvas ArtifactID names, which has at
// most one draft. No save replaces text its sender may not have seen: see
// Revision.
type DraftInput struct {
	ID string `json:"id,omitempty"`
	// NewID is the id a new draft gets, made up by its editor and sent with
	// every try, so that a repeated save is refused rather than stored twice.
	NewID      string          `json:"new_id,omitempty"`
	ArtifactID string          `json:"artifact_id,omitempty"`
	Title      string          `json:"title"`
	Body       string          `json:"body"`
	Files      []media.FileRef `json:"files,omitempty"`
	// Revision is the saved draft this text was made from: 0 when there was
	// none. The save is refused when another one came in between. Without it
	// both texts are kept, and other_draft names the draft with the other.
	Revision *int64 `json:"revision,omitempty"`
	// BaseVersion is the published version of the canvas this text was made
	// from. The draft keeps it for the next editor that opens it; without it
	// the draft keeps the one it has.
	BaseVersion int `json:"base_version,omitempty"`
	// BaseTitle is the title the editor started from, if it told us.
	BaseTitle *string `json:"base_title,omitempty"`
	// Live: the server may keep this text as a version by itself. A save
	// without it makes the draft private again.
	Live bool `json:"live,omitempty"`
	// OnlyYou, on the first save of a new canvas: true starts it hidden and
	// for the owner only, false lets it follow the access level. nil: the app
	// didn't say, so NewNotes decides.
	OnlyYou *bool `json:"only_you,omitempty"`
	// ClientID and ClientName are the phone or browser the save came from;
	// the server sets them from who is signed in. A new draft keeps them.
	ClientID   string `json:"-"`
	ClientName string `json:"-"`
}

// DraftOutput is the draft just saved.
type DraftOutput struct {
	ID        string `json:"id"`
	Title     string `json:"title,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
	// Revision advances on every save; send it with the next one.
	Revision int64 `json:"revision"`
	// OtherDraft is set when a save without a revision met text of another
	// editor, and names the draft that holds it: the canvas's own draft, when
	// the save named no draft and became a new canvas's draft instead, or a
	// new draft the text was moved to before the save replaced it.
	OtherDraft string `json:"other_draft,omitempty"`
	// ArtifactID is the canvas, once the draft has one.
	ArtifactID string `json:"artifact_id,omitempty"`
	// BaseVersion is the version the draft's text counts as made from.
	BaseVersion int `json:"base_version,omitempty"`
}

// PublishDraftInput publishes a draft.
type PublishDraftInput struct {
	ID string
	// Revision is the saved draft the person saw: when it was saved again
	// since, nothing is published. 0 when the app doesn't say: then the
	// client must have saved it last itself.
	Revision int64
	// BaseVersion is the published version the person's text was made from:
	// when the canvas has another one by now, nothing is published. 0 when
	// the app doesn't say: then the draft's own counts, and without that
	// nothing is published when a version was added since the draft was begun.
	BaseVersion int
	// WrittenOn is NoteSave.WrittenOn, for a text that is kept.
	WrittenOn int
	// ClientID is the phone or browser that publishes, "" when not known.
	ClientID string
	// Keep: add the text as a version and leave the draft, for a canvas that
	// saves itself. Without it the draft goes, as apps before 0.3.7 expect.
	Keep bool
}

// DraftView is a canvas draft: private to the owner, never readable by agents
// and never copied anywhere. Body is Markdown; files attached inside it are
// written as ![alt](name) or ![alt](file:<sha256>).
type DraftView struct {
	ID string `json:"id"`
	// ArtifactID is the canvas this draft changes; empty for a new canvas.
	ArtifactID string          `json:"artifact_id,omitempty"`
	Title      string          `json:"title"`
	Body       string          `json:"body"`
	Files      []media.FileRef `json:"files"`
	CreatedAt  int64           `json:"created_at"`
	UpdatedAt  int64           `json:"updated_at"`
	// Revision advances on every save; send it with yours.
	Revision int64 `json:"revision"`
	// BaseVersion is the published version of the canvas the text was made
	// from; left out when the app that saved it didn't say.
	BaseVersion int `json:"base_version,omitempty"`
	// Live: the server keeps this draft's text as versions by itself. Dirty:
	// it holds text that is no version yet.
	Live  bool `json:"live,omitempty"`
	Dirty bool `json:"dirty,omitempty"`
}

// DraftSummary is a draft as the library lists it: what it is called and
// when it changed, without its content.
type DraftSummary struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id,omitempty"`
	Title      string `json:"title"`
	// FirstLine is what a new canvas without a title is called: the first line
	// of its text, as its first version will be.
	FirstLine string `json:"first_line,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
	// ClientID and ClientName are the phone or browser it was started on;
	// empty when that isn't known.
	ClientID   string `json:"client_id,omitempty"`
	ClientName string `json:"client_name,omitempty"`
	// Live: the server keeps this draft's text as versions by itself. Dirty:
	// it holds text that is no version yet.
	Live  bool `json:"live,omitempty"`
	Dirty bool `json:"dirty,omitempty"`
}

// DraftList is the owner's drafts, newest change first.
type DraftList struct {
	Drafts []DraftSummary `json:"drafts"`
	// Revisions says that this server checks the revision a save names;
	// servers before 0.3.2 don't, and leave it out.
	Revisions bool `json:"revisions"`
	// Searched says that these are only the new canvases with the words of the
	// search. Servers before 0.3.15 list all drafts, and leave it out.
	Searched bool `json:"searched,omitempty"`
}
