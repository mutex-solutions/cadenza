package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// PendingMention is a word not yet resolved. NameSeq orders both handle
// changes and acceptances visible at save time, independent of the word.
type PendingMention struct {
	library.Mention
	Seq, NameSeq int64
	Level        string // the most the owner allowed at save time
}

// Mention is the first match for one account on one artifact.
type Mention struct {
	library.Mention
	Person    kernel.OwnerID
	State     string
	InvitedAt time.Time
}

// MentionRepo is the private inbox and its decisions. Claim and delivery
// commit together. A missed name stays claimed until the next week's purge.
type MentionRepo interface {
	AgentPostMentions(context.Context, library.Actor, library.ShowOutput) ([]PostMention, error)
	PendingMentions(context.Context) ([]PendingMention, error)
	ClaimMention(context.Context, int64) (bool, error)
	MarkMentionMember(context.Context, int64) error
	ForgetMention(context.Context, int64) error
	ExpireMentions(context.Context, time.Time) error
	MentionNameChanged(context.Context, kernel.OwnerID, int64) (bool, error)
	AcceptedFromOwner(context.Context, kernel.OwnerID, kernel.OwnerID, int64) (bool, error)
	ListMentions(context.Context, kernel.OwnerID, string) ([]Mention, error)
	StoreMention(context.Context, Mention) error
	MentionLevel(context.Context, kernel.OwnerID) (string, error)
	SetMentionLevel(context.Context, kernel.OwnerID, string, time.Time) error
}

// PostMention is the agent's own word, with a recipient only if they
// accepted something from this owner before this post.
type PostMention struct {
	PendingMention
	Recipient kernel.OwnerID
	Pending   bool
	Decision  string // first decision, only if it belongs to this post and session
	AlreadyIn bool   // a later tag reached a member
}
