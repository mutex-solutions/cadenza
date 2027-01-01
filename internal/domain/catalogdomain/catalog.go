package catalogdomain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Template sources.
const (
	SourceBuiltin = "builtin"
	SourceAgent   = "agent"
	SourceOwner   = "owner"
)

// Catalog limits apply both to saves and to imports.
const (
	MaxVersions  = 50   // the last agent proposal and the number of versions the owner may choose
	MaxNames     = 200  // active custom names of each kind
	MaxNamesEver = 1000 // including removed names still needed by older pages
)

// Stored is one version of a custom template.
type Stored struct {
	Owner      kernel.OwnerID
	Name       string
	Version    int
	Source     string
	Selected   bool // An agent block version previously chosen by the owner.
	Definition json.RawMessage
	CreatedAt  time.Time
	// Blocks are the versions of the owner's blocks a template was made with.
	// Templates from before v0.3.16 name none until such a block changes.
	Blocks map[string]int
}

// Chosen reports whether the version counts toward the owner's limit.
// The first version and owner pastes need no explicit choice.
func (v Stored) Chosen() bool {
	return v.Source != SourceAgent || v.Version == 1 || v.Selected
}

// Repo stores custom templates.
type Repo interface {
	CatalogReader
	Change(context.Context, kernel.OwnerID, func(Writer) error) error
}

// Head records the selected and proposed versions, with times in milliseconds.
type Head struct {
	Kind, Name             string
	Use, Waiting           int
	Used, Deleted, Created int64
}

// Thread identifies one artifact that uses a catalog entry.
type Thread struct{ ID, Title string }

// Writer changes the catalog under the account lock.
type Writer interface {
	CatalogReader
	// SubjectLive locks the computer of an agent's session, so that it can't
	// end meanwhile, and says whether the session is live.
	SubjectLive(ctx context.Context, owner kernel.OwnerID, scope, id string) (bool, error)
	PutHead(context.Context, kernel.OwnerID, Head) error
	// StartTemplate saves version one and selects it for a new name. False
	// means an older template exists even though it has no catalog head.
	StartTemplate(context.Context, *Stored) (bool, error)
	CreateBlock(context.Context, *Stored) error
	// AccountBytes is all of the owner's that counts: the files something of
	// theirs needs, templates, blocks and what opened .cadenza files unfolded to.
	AccountBytes(context.Context, kernel.OwnerID) (int64, error)
	// TemplatesWithout names the template versions that may use a block and
	// don't say which version of it, without their definitions.
	TemplatesWithout(ctx context.Context, owner kernel.OwnerID, block string) ([]Stored, error)
	// KeepBlocks saves only the block versions of a template.
	KeepBlocks(context.Context, *Stored) error
}

// BlockReader checks a filled block within the transaction saving its note.
type BlockReader interface {
	GetBlock(context.Context, kernel.OwnerID, string, int) (*Stored, error)
	Head(context.Context, kernel.OwnerID, string, string) (Head, error)
}

// CatalogReader provides access to definitions, versions and their uses.
type CatalogReader interface {
	BlockReader
	Heads(context.Context, kernel.OwnerID) ([]Head, error)
	// Versions returns only metadata; GetBlock and GetTemplate read one definition.
	Versions(context.Context, kernel.OwnerID, string, string) ([]Stored, error)
	// Threads are the artifacts that use a template or block by this name, at
	// most limit of them, the newest use first.
	Threads(ctx context.Context, owner kernel.OwnerID, name string, limit int) ([]Thread, error)
	CreateTemplate(ctx context.Context, t *Stored) error
	GetTemplate(ctx context.Context, owner kernel.OwnerID, name string, version int) (*Stored, error)
	LatestTemplate(ctx context.Context, owner kernel.OwnerID, name string) (*Stored, error)
	ListLatestTemplates(ctx context.Context, owner kernel.OwnerID) ([]Stored, error)
}
