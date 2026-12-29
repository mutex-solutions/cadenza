package catalog

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// A template keeps the block versions it was made with until it is saved
// again. Its row names them. Rows of v0.3.14 and v0.3.15 don't: for them they
// follow from when each version was added, which ones the owner chose, and what
// the template's example fits. That answer could change with the owner's next
// choice, so keepLooks writes it down just before.

// anyBlock lets a stored template be read without its blocks.
func anyBlock(name string) (*template.CustomBlock, int, bool) {
	return nil, 0, template.CustomName(name)
}

func customBlocks(d template.Definition) []string {
	var names []string
	seen := map[string]bool{}
	for _, slot := range d.Slots {
		if name := string(slot.Block); !slot.Block.Valid() && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}

// madeBlocks finds the blocks of one stored template, in the versions it was
// made with. It reads the template once and each block once, so one is made
// for a request and shared.
type madeBlocks struct {
	row   *catalogdomain.Stored
	names []string // of the owner's blocks it has slots for
	// find looks a block up. A deleted one is unknown.
	find template.BlockLookup

	example  template.StoredExample
	readable bool
	inUse    map[string]int // of the blocks found
	tries    int            // versions it may still try, for all its blocks
}

// maxTries is how many earlier versions of its blocks a template that names
// none tries, all its blocks together. One block can have more versions: those
// the owner chose and an agent's proposals each have a limit (full).
const maxTries = 50

func madeWith(ctx context.Context, r catalogdomain.CatalogReader, owner kernel.OwnerID, row *catalogdomain.Stored) *madeBlocks {
	m := &madeBlocks{row: row, inUse: map[string]int{}, tries: maxTries}
	d, example, err := template.OpenStored(row.Definition)
	m.names, m.example, m.readable = customBlocks(d), example, err == nil
	m.find = cachedBlocks(func(name string) (*template.CustomBlock, int, bool) {
		h, err := r.Head(ctx, owner, "block", name)
		if err != nil || h.Deleted != 0 {
			return nil, 0, false
		}
		m.inUse[name] = h.Use
		return m.version(ctx, r, owner, h)
	})
	return m
}

// version is the version the template names. Without one it prefers the
// version in use if that is as old as the template, then the newest that was once in use before the template was saved, then the
// one in use now, then any other that was in use. The example must fit it.
func (m *madeBlocks) version(ctx context.Context, r catalogdomain.CatalogReader, owner kernel.OwnerID, h catalogdomain.Head) (*template.CustomBlock, int, bool) {
	read := func(version int) (b *template.CustomBlock, before, fits bool) {
		stored, block := usedVersion(ctx, r, owner, h, version)
		if block == nil {
			return nil, false, false
		}
		return block, !stored.CreatedAt.After(m.row.CreatedAt), m.readable && m.example.Fits(*block)
	}
	if version := m.row.Blocks[h.Name]; version > 0 {
		if b, _, fits := read(version); fits {
			return b, version, true
		}
	}
	inUse, before, fits := read(h.Use)
	if before && fits {
		return inUse, h.Use, true
	}
	if !m.readable || m.tries == 0 {
		return inUse, h.Use, inUse != nil
	}
	versions, err := r.Versions(ctx, owner, "block", h.Name)
	if err != nil {
		return nil, 0, false
	}
	older, others := earlierVersions(versions, h, m.row.CreatedAt)
	if fits {
		others = nil
	}
	for _, version := range append(older, others...) {
		if m.tries == 0 {
			break
		}
		m.tries--
		if b, _, ok := read(version); ok {
			return b, version, true
		}
	}
	return inUse, h.Use, inUse != nil
}

// usedVersion reads a version of a block that is or was in use; the block is
// nil if there is none that can be read.
func usedVersion(ctx context.Context, r catalogdomain.CatalogReader, owner kernel.OwnerID, h catalogdomain.Head, version int) (*catalogdomain.Stored, *template.CustomBlock) {
	stored, err := r.GetBlock(ctx, owner, h.Name, version)
	if err != nil || !wasInUse(h, *stored) {
		return nil, nil
	}
	block, err := template.StoredBlock(h.Name, stored.Definition)
	if err != nil {
		return nil, nil
	}
	return stored, &block
}

// keepLooks writes down which version of a block the templates from before
// v0.3.16 show, while it is still the one in use that h names.
func keepLooks(ctx context.Context, w catalogdomain.Writer, owner kernel.OwnerID, h catalogdomain.Head) error {
	rows, err := w.TemplatesWithout(ctx, owner, h.Name)
	if err != nil {
		return err
	}
	for _, found := range rows {
		row, err := w.GetTemplate(ctx, owner, found.Name, found.Version)
		if err != nil {
			return err
		}
		m := madeWith(ctx, w, owner, row)
		if !slices.Contains(m.names, h.Name) {
			continue
		}
		_, version, ok := m.version(ctx, w, owner, h)
		if !ok {
			continue
		}
		if row.Blocks == nil {
			row.Blocks = map[string]int{}
		}
		row.Blocks[h.Name] = version
		if err := w.KeepBlocks(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// versionsOf are the versions of the owner's blocks a definition was checked with.
func versionsOf(d template.Definition, blocks template.BlockLookup) map[string]int {
	versions := map[string]int{}
	for _, name := range customBlocks(d) {
		if _, version, ok := blocks(name); ok {
			versions[name] = version
		}
	}
	return versions
}

// earlierVersions splits the versions that were once in use into those from
// before a template was saved and the others, each the newest first.
func earlierVersions(versions []catalogdomain.Stored, h catalogdomain.Head, saved time.Time) (older, others []int) {
	for _, v := range versions {
		switch {
		case v.Version == h.Use || v.Version == h.Waiting || !chosen(v):
		case v.CreatedAt.After(saved):
			others = append(others, v.Version)
		default:
			older = append(older, v.Version)
		}
	}
	return older, others
}

// chosen says whether a version was ever in use. The first one and what the
// owner pasted need no choice; a later proposal of an agent does.
func chosen(v catalogdomain.Stored) bool {
	return v.Source != catalogdomain.SourceAgent || v.Version == 1 || v.Selected
}

// wasInUse says whether pages and templates may name this version: it is in use
// or was. An imported one may name a version that only waits.
func wasInUse(h catalogdomain.Head, v catalogdomain.Stored) bool {
	return v.Version == h.Use || v.Version != h.Waiting && chosen(v)
}

// kept lists the blocks of which the template keeps another
// version than the one in use.
func (m *madeBlocks) kept() ([]Block, []*template.CustomBlock) {
	var kept []Block
	var definitions []*template.CustomBlock
	for _, name := range m.names {
		b, version, ok := m.find(name)
		if ok && m.inUse[name] != version {
			kept = append(kept, Block{Name: name, Version: version, InUse: m.inUse[name]})
			definitions = append(definitions, b)
		}
	}
	return kept, definitions
}

// blockFields is what filling a block takes: its fields and guide, without
// the markup.
func blockFields(b *template.CustomBlock) json.RawMessage {
	raw, _ := json.Marshal(struct {
		Name   string           `json:"name"`
		Guide  string           `json:"guide,omitempty"`
		Fields []template.Field `json:"fields"`
	}{b.Name, b.Guide, b.Fields})
	return raw
}

// proposedAgain says whether a deleted entry was added again since. It stays
// deleted until the owner chooses a version.
func proposedAgain(ctx context.Context, r catalogdomain.CatalogReader, owner kernel.OwnerID, h catalogdomain.Head) (bool, error) {
	if h.Deleted == 0 || h.Waiting == 0 {
		return false, nil
	}
	get := r.GetTemplate
	if h.Kind == "block" {
		get = r.GetBlock
	}
	row, err := get(ctx, owner, h.Name, h.Waiting)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil && row.CreatedAt.UnixMilli() >= h.Deleted, err
}
