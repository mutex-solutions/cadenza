package spec

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// ThreadViewQuery asks for less than the whole artifact.
type ThreadViewQuery struct {
	// "summary" returns the thread heading, "latest" also its newest post.
	// Both leave questions and replies empty. Omit for the full view.
	View string `json:"view,omitempty"`
}

// ThreadView is everything the apps need to show one thread.
type ThreadView struct {
	Thread    ThreadSummary  `json:"thread"`
	Posts     []PostView     `json:"posts"`
	Questions []QuestionView `json:"questions"`
	Replies   []ReplyView    `json:"replies"`
	// Origin is set on an artifact opened from a .cadenza file.
	Origin *FileOrigin `json:"origin,omitempty"`
	// ArchivedBy is set while the artifact is archived and an agent did it.
	ArchivedBy *ArchivedBy `json:"archived_by,omitempty"`
	// Draft is set on a canvas that has a draft.
	Draft *NoteDraft `json:"draft,omitempty"`
	// Titled is told to the owner of a canvas whose latest version is the text
	// now: false when nobody wrote its title and the server took it from the
	// text. Left out when that isn't known, as before 0.3.16.
	Titled *bool `json:"titled,omitempty"`
}

// NoteDraft is the draft of a canvas as its thread names it: where the
// editor saves to, and whether it holds text that is no version yet.
type NoteDraft struct {
	ID          string `json:"id"`
	Revision    int64  `json:"revision"`
	BaseVersion int    `json:"base_version,omitempty"`
	Live        bool   `json:"live,omitempty"`
	Dirty       bool   `json:"dirty,omitempty"`
	UpdatedAt   int64  `json:"updated_at"`
}

// PostView is one post as the owner sees it.
type PostView struct {
	// SaveID identifies an invited writer’s save, visible only to that writer.
	SaveID       string `json:"save_id,omitempty"`
	Lang         string `json:"lang,omitempty"`
	QuestionOnly bool   `json:"question_only,omitempty"`
	ID           string `json:"id"`
	Seq          int    `json:"seq"`
	Title        string `json:"title"`
	// MadeBy is who made this version. Only the owner's own library and
	// agents that can read the artifact see it, never a copy. Name the writer before the text.
	MadeBy      *MadeBy          `json:"made_by,omitempty"`
	Summary     string           `json:"summary,omitempty"` // the Markdown source: a canvas body, for editing
	SummaryHTML string           `json:"summary_html,omitempty"`
	Attachments []AttachmentView `json:"attachments"`
	CreatedAt   int64            `json:"created_at"`
	// BaseVersion is the version it was made from, when its maker said.
	BaseVersion int `json:"base_version,omitempty"`
	// RestoredFrom is the seq of the version this one puts back; left out for
	// a new one, and in what agents and copies get.
	RestoredFrom int `json:"restored_from,omitempty"`
	// Author is the person or agent who made it when that is not the owner.
	Author *Author `json:"author,omitempty"`
}

// Author names a person or agent who wrote or made something beside the owner.
type Author struct {
	Person
	// Agent: the writer is an agent. Name includes the label for older apps.
	Agent bool `json:"agent,omitempty"`
	// You: it is the caller.
	You bool `json:"you,omitempty"`
}

// MadeBy is who made a version: the owner, or an agent session with the
// names it and its computer had then. A version from before makers were
// recorded has only the kind.
type MadeBy struct {
	Kind      string `json:"kind"` // agent, owner or person
	SessionID string `json:"session_id,omitempty"`
	Agent     string `json:"agent,omitempty"`
	Machine   string `json:"machine,omitempty"`
	// From says who it is when an invited person made it (kind "person").
	From string `json:"from,omitempty"`
	// Ended: that session gets nothing more. Only the owner's apps are told.
	Ended bool `json:"ended,omitempty"`
}

// AgentRef names an agent session for the owner's apps.
type AgentRef struct {
	SessionID string `json:"session_id"`
	Agent     string `json:"agent,omitempty"`
	Machine   string `json:"machine,omitempty"`
	// Ended: the session's key stopped working; it gets nothing more.
	Ended bool `json:"ended,omitempty"`
}

// AttachmentView is a stored attachment. For templates, Data is the filled
// data with markdown slots already rendered to sanitized HTML.
type AttachmentView struct {
	Index    int             `json:"index"`
	Template string          `json:"template,omitempty"`
	Version  int             `json:"version,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
	File     *media.FileRef  `json:"file,omitempty"`
}

// QuestionView is one question as the owner sees it.
type QuestionView struct {
	ID         string   `json:"id"`
	PostID     string   `json:"post_id,omitempty"`
	TextHTML   string   `json:"text_html"`
	Choices    []string `json:"choices,omitempty"`
	Waiting    bool     `json:"waiting"`
	Status     string   `json:"status"`
	ReplacedBy string   `json:"replaced_by,omitempty"`
	// Review: the agent asks for the owner's OK, answered with a verdict.
	Review    bool  `json:"review,omitempty"`
	CreatedAt int64 `json:"created_at"`
	// N is the question's place, from 1, among those sent with its post.
	N     int    `json:"n,omitempty"`
	Key   string `json:"key,omitempty"`
	Group string `json:"group,omitempty"`
	// At is the part the question comes after; without it, it shows at the top.
	At        *Place `json:"at,omitempty"`
	Recommend string `json:"recommend,omitempty"`
	Reason    string `json:"reason,omitempty"`
	// AskHTML is the question alone, set when TextHTML also holds the
	// proposal or the recommendation for apps that don't know them.
	AskHTML string `json:"ask_html,omitempty"`
	// ProposalHTML: answered with a decision (approve, change or reject).
	ProposalHTML string `json:"proposal_html,omitempty"`
	ClosedAt     int64  `json:"closed_at,omitempty"`
	// AskedBy is the agent session that asked: its answer goes there.
	AskedBy *AgentRef `json:"asked_by,omitempty"`
}

// ReplyMention marks an @name in text, note or agent_reply. Offsets are
// UTF-16 code units, end exclusive. No account lookup is implied.
type ReplyMention struct {
	Field string `json:"field"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// ReplyView is one owner reply with the agent's answer and delivery state.
type ReplyView struct {
	Response
	Mentions     []ReplyMention `json:"mentions,omitempty"`
	AgentReply   string         `json:"agent_reply,omitempty"`
	AgentReplyAt int64          `json:"agent_reply_at,omitempty"`
	Delivered    bool           `json:"delivered"`
	// SessionEnded, on an answer: the agent session it is for has ended, so
	// it can't be corrected. A correction that waits already still reaches an
	// expired session if the agent resumes it.
	SessionEnded bool `json:"session_ended,omitempty"`
	// To is the agent session it is for; absent when nobody gets it.
	To *AgentRef `json:"to,omitempty"`
	// Author is the person or agent who wrote it when that is not the owner.
	Author *Author `json:"author,omitempty"`
}

// AnswerInput answers a question. A review question takes a Verdict
// (approve, or request_changes, usually with Text) instead of a choice.
type AnswerInput struct {
	Choice  string `json:"choice,omitempty"`
	Text    string `json:"text,omitempty"`
	Verdict string `json:"verdict,omitempty"`
	// PostID names the round the owner reviewed; on a review verdict it must
	// still be the thread's latest post, or the answer is rejected as stale.
	PostID string `json:"post_id,omitempty"`
	// Spot is the part of that round a request for changes is about.
	Spot  *Spot           `json:"spot,omitempty"`
	Files []media.FileRef `json:"files,omitempty"`
	// Artifacts are your uploads and canvases to attach: agents on the
	// machine of the agent that gets the reply get access to each.
	Artifacts []string `json:"artifacts,omitempty"`
	// Again corrects an answer the agent already has: the question stays
	// answered and the agent gets this one as a correction.
	Again bool `json:"again,omitempty"`
	// Decision answers a proposal: approve, change (Text is the new
	// wording) or reject. Note is the remark that goes with it.
	Decision string `json:"decision,omitempty"`
	Note     string `json:"note,omitempty"`
	// Skip leaves the question out: the agent is told not to wait for it.
	Skip bool `json:"skip,omitempty"`
	// SessionID sends it to this agent session instead of the one that
	// asked: one that can edit the artifact.
	SessionID string `json:"session_id,omitempty"`
}

// ReplyInput is a note, verdict, pinned comment or sketch on a post.
type ReplyInput struct {
	PostID  string          `json:"post_id"`
	Kind    string          `json:"kind"`
	Text    string          `json:"text,omitempty"`
	Verdict string          `json:"verdict,omitempty"`
	Spot    *Spot           `json:"spot,omitempty"`
	Files   []media.FileRef `json:"files,omitempty"`
	Extra   json.RawMessage `json:"extra,omitempty"` // sketch: text labels
	// Artifacts are your uploads and canvases to attach, as in AnswerInput.
	Artifacts []string `json:"artifacts,omitempty"`
	// SessionID sends it to this agent session instead of the one that made
	// the version: one that can edit the artifact.
	SessionID string `json:"session_id,omitempty"`
	// SendID names this send, made by the app as in SendAnswersInput: the
	// same reply again with it stores nothing and returns the first one.
	SendID string `json:"send_id,omitempty"`
}

// ReplyOutput is the reply the owner just added.
type ReplyOutput struct {
	// Pending echoes only names written by the owner, never an account match.
	Mentions []MentionResult `json:"mentions,omitempty"`
	ReplyID  string          `json:"reply"`
	// To is the agent session that gets it; absent when nobody does.
	To *AgentRef `json:"to,omitempty"`
	// TakenBack: the same send stored this reply earlier and you took it
	// back since, so nothing is there.
	TakenBack bool `json:"taken_back,omitempty"`
}

// ThreadStatusInput sets a thread's status.
type ThreadStatusInput struct {
	Status string `json:"status"` // approved, archived, active
	// PostID is the round being approved: required when approving, and must
	// still be the thread's latest post.
	PostID string `json:"post_id,omitempty"`
}

// Event is one numbered change.
type Event struct {
	Seq      int64  `json:"seq"`
	Kind     string `json:"kind"`
	ThreadID string `json:"thread,omitempty"`
	RefID    string `json:"ref,omitempty"`
	At       int64  `json:"at"`
}

// EventQuery selects the changes to return.
type EventQuery struct {
	After int64 `json:"after,omitempty"`
	// Latest asks only for the initial cursor, not the history before it.
	Latest bool `json:"latest,omitempty"`
}

// EventList is a page of the change log.
type EventList struct {
	Events []Event `json:"events"`
	// Reset is true when the caller is too far behind: reload everything.
	Reset bool  `json:"reset,omitempty"`
	Last  int64 `json:"last"`
}

// Event kinds.
const (
	EventThreadCreated   = "thread.created"
	EventThreadStatus    = "thread.status"
	EventThreadReady     = "thread.ready" // the agent finished (cadenza done)
	EventPostAdded       = "post.added"
	EventQuestionAsked   = "question.asked"
	EventQuestionChanged = "question.changed"
	EventReplyAdded      = "reply.added"
	EventReplyDelivered  = "reply.delivered"
	EventReplyTakenBack  = "reply.taken_back" // the owner took back a reply the agent had not picked up
	EventAgentReplied    = "reply.agent_replied"
	EventMachineChanged  = "machine.changed" // paired, renamed or removed, or one of its sessions revoked
	// Who can read what. The event's thread is the artifact, when there is one.
	EventAccessLevel     = "access.level"     // the access level changed
	EventAccessChanged   = "access.changed"   // an artifact's rule or Hidden changed, or a mute
	EventAccessGranted   = "access.granted"   // a grant was given
	EventAccessRevoked   = "access.revoked"   // a grant was removed
	EventAccessRequested = "access.requested" // an agent asked to read an artifact
	EventAccessDecided   = "access.decided"   // the owner answered a request
)

// DeviceInput registers a phone or browser that receives notifications.
type DeviceInput struct {
	Provider string          `json:"provider"` // webpush, unifiedpush, relay, expo, fcm
	Token    json.RawMessage `json:"token"`    // provider specific: web push subscription JSON, Expo token string, FCM token
	Name     string          `json:"name"`
	// Keys is whether the app can show a request to use a key.
	Keys bool `json:"keys,omitempty"`
}

// DeviceBadgeInput is what needs the owner on a phone's other sources, as
// the phone last counted it.
type DeviceBadgeInput struct {
	Others int `json:"others"` // 0 to 99999
}

// DeviceOutput is the device just registered.
type DeviceOutput struct {
	DeviceID string `json:"device_id"`
}

// Device is a registered phone or browser, without its token.
type Device struct {
	ID        string `json:"id"`
	Provider  string `json:"provider"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	LastOKAt  int64  `json:"last_ok_at"`
}

// DeviceList is the owner's registered devices.
type DeviceList struct {
	Devices []Device `json:"devices"`
}

// PushConfig tells the apps which push providers the server can use.
type PushConfig struct {
	Providers      []string `json:"providers"`
	VAPIDPublicKey string   `json:"vapid_public_key,omitempty"`
	// RelayURL and RelayServer are set when the "relay" provider is on: the
	// official apps register their push token at the relay for this server
	// id and give the server only the sealed handle it returns.
	RelayURL    string `json:"relay_url,omitempty"`
	RelayServer string `json:"relay_server,omitempty"`
}

// NotificationLog is the most recent notifications sent.
type NotificationLog struct {
	Items []NotificationEntry `json:"items"`
}

// NotificationEntry is one notification sent, or tried, to one device.
type NotificationEntry struct {
	ID        string `json:"id"`
	Device    string `json:"device"`
	Provider  string `json:"provider"`
	Kind      string `json:"kind,omitempty"` // question, review, request, publish, shared, device, summary, test
	Title     string `json:"title"`
	Body      string `json:"body"`
	Status    string `json:"status"` // sent, failed; held by quiet hours, then summarized
	Error     string `json:"error,omitempty"`
	CreatedAt int64  `json:"created_at"`
}

// SyncedSetting is one synced setting: its value, when it changed (ms since
// the epoch) and the client that changed it.
type SyncedSetting struct {
	V  json.RawMessage `json:"v"`
	T  int64           `json:"t"`
	By string          `json:"by,omitempty"`
}

// SyncedSettings is one category of settings a phone or browser syncs
// through this source (appearance, notifications, sources or notes), by key. The
// server keeps the newer value of each key. Credentials never sync.
type SyncedSettings struct {
	Settings map[string]SyncedSetting `json:"settings"`
}
