package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// PendingMention is a word not yet resolved. NameSeq orders handle
// changes, permissions and acceptances visible at save time.
type PendingMention struct {
	library.Mention
	Seq, NameSeq int64
	Level        string // the most the owner allowed at save time
}

// MentionTurn is whose words are looked up next. Each owner has a turn, the
// first one the owner after After; within an owner the oldest word goes first.
type MentionTurn struct {
	After   kernel.OwnerID
	Waiting []kernel.OwnerID // people whose own words have to wait
	// WaitingAgents are the owners whose agents' words have to wait.
	WaitingAgents []kernel.OwnerID
}

// Mention is the first match on an artifact, or a later owner prompt.
type Mention struct {
	library.Mention
	Person    kernel.OwnerID
	State     string
	InvitedAt time.Time
	PromptSeq int64  // nonzero for a separate confirmation of the owner’s own word
	Remember  bool   // Allow would apply to later agent mentions too.
	Level     string // what those later mentions give: the owner's setting now
}

// MentionStanding separates earlier, settled words from new invitations.
type MentionStanding struct{ Known, Settled bool }

// MentionRepo is the private inbox and its decisions. Claim and delivery
// commit together. A missed name stays claimed until the next week's purge.
type MentionRepo interface {
	AgentPostMentions(context.Context, library.Actor, library.ShowOutput) ([]PostMention, error)
	PendingMentions(context.Context, MentionTurn) ([]PendingMention, error)
	// EarlierMentions are the pending words a word has to wait for.
	EarlierMentions(context.Context, int64) ([]PendingMention, error)
	ClaimMention(context.Context, int64) (bool, error)
	MarkMentionMember(context.Context, int64) error
	KeepOwnerPrompt(context.Context, int64, string) error
	ClearOwnerPrompt(context.Context, kernel.OwnerID, string, string) error
	OwnerPrompts(context.Context, kernel.OwnerID, string) ([]Mention, error)
	ForgetMention(context.Context, int64) error
	ExpireMentions(context.Context, time.Time) error
	MentionNameChanged(context.Context, kernel.OwnerID, int64) (bool, error)
	MentionStanding(context.Context, kernel.OwnerID, kernel.OwnerID, int64) (MentionStanding, error)
	ListMentions(context.Context, kernel.OwnerID, string) ([]Mention, error)
	StoreMention(context.Context, Mention) error
	MentionSettings(context.Context, kernel.OwnerID) (MentionSettings, error)
	ForgetMentionPermission(context.Context, kernel.OwnerID, kernel.OwnerID) error
	// WithdrawMention is for a person the owner took something from by name. It
	// counts more than what the person accepted.
	WithdrawMention(context.Context, kernel.OwnerID, kernel.OwnerID) error
	// AllowMentions remembers a person for the agents' later mentions and closes
	// their other open questions about them, without inviting.
	AllowMentions(context.Context, kernel.OwnerID, kernel.OwnerID) error
	MentionLevel(context.Context, kernel.OwnerID) (string, error)
	SetMentionLevel(context.Context, kernel.OwnerID, string, time.Time) error
}

// PostMention is the agent's own word, with a recipient only if they
// were known to this owner before this post.
type PostMention struct {
	PendingMention
	Recipient kernel.OwnerID
	Pending   bool
	Decision  string // first decision, only if it belongs to this post and session
	AlreadyIn bool   // a later tag reached a member
}
