package library

import (
	"context"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Drafts store the owner's canvas drafts. Get methods return a kernel
// NotFound error when nothing matches.
type Drafts interface {
	CreateDraft(ctx context.Context, d *Draft) error
	// AddDraft is to CreateDraft what AddThread is to CreateThread.
	AddDraft(ctx context.Context, d *Draft) error
	GetDraft(ctx context.Context, owner kernel.OwnerID, id string) (*Draft, error)
	// GetDraftForUpdate is GetDraft holding the draft's row lock until the
	// transaction ends, so a save cannot slip in before a publish deletes it.
	GetDraftForUpdate(ctx context.Context, owner kernel.OwnerID, id string) (*Draft, error)
	// ArtifactDraft is the draft of a published canvas.
	ArtifactDraft(ctx context.Context, owner kernel.OwnerID, artifactID string) (*Draft, error)
	UpdateDraft(ctx context.Context, d *Draft) error
	// MarkDraftKept records that the draft's text is a version of its canvas
	// (ArtifactID, BaseVersion) or holds nothing to keep; the revision stays.
	MarkDraftKept(ctx context.Context, d *Draft) error
	// ListDraftsToKeep lists live drafts of every account that hold text
	// that is no version and had no save since idleSince, oldest first: at
	// most limit of them after the draft after (its zero value: from the start).
	ListDraftsToKeep(ctx context.Context, idleSince time.Time, after DraftRef, limit int) ([]DraftRef, error)
	DeleteDraft(ctx context.Context, owner kernel.OwnerID, id string) error
	// CountDrafts counts the drafts that have no canvas.
	// ListDrafts lists all the owner's drafts, newest change first,
	// without their files, each with its client's name. Only one of a new
	// canvas without a title has the start of its body.
	ListDrafts(ctx context.Context, owner kernel.OwnerID) ([]Draft, error)
	// ListNewDraftTexts is the title and body of the drafts that have no
	// canvas, by id: at most limit of them after the draft after ("": from
	// the start).
	ListNewDraftTexts(ctx context.Context, owner kernel.OwnerID, after string, limit int) ([]Draft, error)
	CountDrafts(ctx context.Context, owner kernel.OwnerID) (int, error)
}

// Removal is deleting an artifact and what goes with it, in one
// transaction, so nothing of it is left that could open it again.
type Removal interface {
	// RemoveArtifact deletes t's row, so every read of artifacts leaves it
	// out, and records it as deleted at at, with what Restore needs: call it
	// before anything else of it is removed. Its posts, replies and files
	// stay until deletion and retention removes them.
	RemoveArtifact(ctx context.Context, t *Thread, at time.Time) error
	// HasActiveCopies reports whether a copy the owner sent out of the
	// artifact is not removed yet.
	HasActiveCopies(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error)
	// WasDeleted reports whether the artifact was deleted.
	WasDeleted(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error)
	// RemoveStars deletes every owner's star on the artifact.
	RemoveStars(ctx context.Context, artifactID string) error
	// EndArtifactAccess removes what the permission context holds for the
	// artifact: its grants, its rule and Hidden flag, and its open access
	// requests and agents' open requests to publish or send it (closed as
	// expired).
	EndArtifactAccess(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]EndedAccess, error)
}

// EndedAccess is a grant removed or a request closed with its artifact.
type EndedAccess struct {
	Kind  string // spec.EventAccessRevoked for a grant, spec.EventAccessDecided for a request
	RefID string // the grant or request
}

// ArtifactSettings reads and stores an owner artifact's rule and Hidden flag
// in the transaction that creates the artifact, so it never exists with
// another audience.
type ArtifactSettings interface {
	GetArtifactSetting(ctx context.Context, owner kernel.OwnerID, artifactID string) (permissiondomain.Setting, error)
	SaveArtifactSetting(ctx context.Context, owner kernel.OwnerID, s permissiondomain.Setting) error
}

// AgentSessions reads the session an answer is for in the transaction that
// corrects it, under the machine's lock (hold). Outside one, use Sessions.
type AgentSessions interface {
	// GetAgentSession returns one agent session, ended or not, or a NotFound
	// error.
	GetAgentSession(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, error)
}

// ReplyGrants store the access an owner gives by attaching their artifact to
// a reply, in the reply's transaction.
type ReplyGrants interface {
	// SubjectLive takes the request lock of the machine (or the session's
	// machine) and reports whether it is still there, as the permission
	// context's grants do: removing a machine takes the same lock, so a
	// grant written next in the transaction never names a removed one.
	SubjectLive(ctx context.Context, owner kernel.OwnerID, scope, id string) (bool, error)
	// GrantForReply stores g, or links the reply to the equivalent grant
	// another reply already created, and reports whether a new grant was
	// stored. A direct or requested grant is left to its own origin.
	GrantForReply(ctx context.Context, g *permissiondomain.Grant) (bool, error)
	// DeleteReplyGrants removes replyID's links to its grants and deletes the
	// grants no other reply still needs, returning the deleted grants so
	// taking back a reply revokes only what it alone added.
	DeleteReplyGrants(ctx context.Context, owner kernel.OwnerID, replyID string) ([]permissiondomain.Grant, error)
}
