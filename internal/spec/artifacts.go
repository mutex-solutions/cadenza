package spec

import "github.com/mutex-solutions/cadenza/internal/media"

// The owner's own artifacts: uploads and canvases. They are
// threads whose author is the owner; each publish is a post, numbered as the
// artifact's version, and agents read only the latest published one. A
// canvas is written as a draft, which only the owner ever sees.

// Kinds of artifact (ArtifactKind).
const (
	KindDrawing = "drawing"
	KindPage    = "page"
	KindPost    = "post"   // an agent's work, from cadenza post
	KindUpload  = "upload" // one or more files the owner added in one go
	KindCanvas  = "canvas" // a Markdown page the owner wrote, with files attached
)

// MaxCanvasBody is the longest canvas body, in characters.
const MaxCanvasBody = 100000

// MaxDrafts is how many canvas drafts one owner may keep at once; the
// drafts list always holds all of them.
const MaxDrafts = 200

// Events about the owner's artifacts. The event's thread is the artifact.
const (
	// EventArtifactPublished is a new version (ref: its post), or an
	// unpublished artifact published again (ref: the artifact).
	EventArtifactPublished   = "artifact.published"
	EventArtifactUnpublished = "artifact.unpublished"
	EventArtifactRenamed     = "artifact.renamed"
	EventArtifactDeleted     = "artifact.deleted"
	// EventArtifactRestored is a delete undone.
	EventArtifactRestored = "artifact.restored"
	// EventDraftChanged is a draft saved, discarded or published (ref: the
	// draft). Its thread is the canvas, or empty for a canvas not published yet.
	EventDraftChanged = "draft.changed"
)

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
}

// PublishOutput is the artifact and the version just published.
type PublishOutput struct {
	ArtifactID string `json:"artifact_id"`
	PostID     string `json:"post_id"`
	Version    int    `json:"version"`
	// Rule, MachineID and Hidden echo the audience in effect for an upload,
	// so a new app can tell an older server ignored them.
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
	// NewID is the id to give a new draft: "d_" and 26 random characters of
	// a-z and 2-7, sent again with every try of its first save. The save is
	// refused when the draft exists already. Without it the server makes one.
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
	// BaseTitle is the title the editor started from. A new draft with
	// that title takes the canvas's current name under the canvas lock.
	BaseTitle *string `json:"base_title,omitempty"`
	// Live says that the canvas saves itself: the server keeps this text as
	// a version after a pause, when asked, and before an agent reads it. A
	// save without it makes the draft private again.
	Live bool `json:"live,omitempty"`
	// OnlyYou, on the first save of a new canvas: true starts it hidden and for
	// you only when it gets its first version, false lets it follow your access
	// level. Without it, your synced setting for new notes decides, and a note
	// is for you only unless you chose otherwise there.
	OnlyYou *bool `json:"only_you,omitempty"`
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

// PublishDraftQuery names the draft's text to publish. It is a query so that
// apps before 0.3.2, which publish without a body, keep working.
type PublishDraftQuery struct {
	// Revision is the saved draft the person saw: when it was saved again
	// since, nothing is published. Without it the draft is published only if
	// the same app saved it last.
	Revision int64 `json:"revision,omitempty"`
	// BaseVersion is the published version the person's text was made from:
	// when the canvas has another one by now, nothing is published, and the
	// conflict names the canvas. Without it the draft's own counts; when that
	// is unknown too, nothing is published if a version was added since the
	// draft was begun.
	BaseVersion int `json:"base_version,omitempty"`
	// Keep adds the text as a version and leaves the draft, for a canvas
	// that saves itself (a live draft). Text the latest version holds adds
	// nothing. Without it the draft is deleted after the publish.
	Keep bool `json:"keep,omitempty"`
	// WrittenOn is NoteSaveInput.WrittenOn, with keep.
	WrittenOn int `json:"written_on,omitempty"`
}

// DiscardDraftQuery names the draft's text to discard.
type DiscardDraftQuery struct {
	// Revision is the saved draft the person saw: when it was saved again
	// since, it stays.
	Revision int64 `json:"revision,omitempty"`
}

// DiscardDraftOutput says what is left of a draft that is gone.
type DiscardDraftOutput struct {
	// ArtifactID is the canvas the draft belonged to, whose versions stay;
	// empty when no version of it was ever made. A server before 0.3.8
	// doesn't say.
	ArtifactID *string `json:"artifact_id,omitempty"`
}

// Draft is a canvas draft: private to the owner, never readable by agents
// and never copied anywhere. Body is Markdown; files attached inside it are
// written as ![alt](name) or ![alt](file:<sha256>).
type Draft struct {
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

// DraftsQuery is the query string of GET /api/v1/drafts.
type DraftsQuery struct {
	// Q lists only the new canvases whose title or text has every word. The
	// library's own search finds a canvas from its first version on.
	Q string `json:"q,omitempty"`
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

// PutBackInput names an earlier version of an artifact to put back.
type PutBackInput struct {
	// Version is the earlier version's number (the seq of its post).
	Version int `json:"version"`
	// BaseVersion is the newest number the person has seen: when the
	// artifact has another one by now, nothing is put back, and the conflict
	// names the artifact.
	BaseVersion int `json:"base_version"`
}

// RenameArtifactInput renames one of the owner's artifacts.
type RenameArtifactInput struct {
	Title string `json:"title"`
}
