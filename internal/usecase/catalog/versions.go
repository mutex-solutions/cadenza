package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

func (s *Service) blocks(ctx context.Context, owner kernel.OwnerID) template.BlockLookup {
	return s.pinnedBlocks(ctx, owner, nil)
}

// cachedBlocks asks find once for each name that isn't built in.
func cachedBlocks(find template.BlockLookup) template.BlockLookup {
	type match struct {
		b *template.CustomBlock
		v int
	}
	cache := map[string]match{}
	return func(name string) (*template.CustomBlock, int, bool) {
		if v, ok := cache[name]; ok {
			return v.b, v.v, v.b != nil
		}
		if _, builtIn := template.Builtin(name); builtIn {
			return nil, 0, false
		}
		b, v, ok := find(name)
		if !ok {
			b = nil
		}
		cache[name] = match{b, v}
		return b, v, ok
	}
}

func (s *Service) pinnedBlocks(ctx context.Context, owner kernel.OwnerID, pins map[string]int) template.BlockLookup {
	return cachedBlocks(func(name string) (*template.CustomBlock, int, bool) {
		h, err := s.repo.Head(ctx, owner, "block", name)
		if err != nil || h.Deleted != 0 && pins[name] == 0 {
			return nil, 0, false
		}
		if pins[name] > 0 {
			h.Use = pins[name]
		}
		b, err := s.blockAt(ctx, owner, name, h.Use)
		if err != nil {
			return nil, 0, false
		}
		return b, h.Use, true
	})
}

// Definition limits apply on save, not when reading a version already in use.
func (s *Service) blockAt(ctx context.Context, owner kernel.OwnerID, name string, version int) (*template.CustomBlock, error) {
	row, err := s.repo.GetBlock(ctx, owner, name, version)
	if err != nil {
		return nil, err
	}
	b, err := template.StoredBlock(name, row.Definition)
	return &b, err
}

var external = regexp.MustCompile(`(?i)(?:(?:https?|wss?):)?//[^"'\s()<>]+`)

func addressWarnings(text string) []string {
	var warnings []string
	for _, loc := range external.FindAllStringIndex(text, -1) {
		address := text[loc[0]:loc[1]]
		// A scheme-relative URL needs an address context, not just two
		// slashes in prose or at the start of a script comment.
		if strings.HasPrefix(address, "//") {
			before := strings.TrimRight(text[:loc[0]], " \t\r\n")
			if len(before) == 0 || !strings.ContainsRune(`"'=(,`, rune(before[len(before)-1])) {
				continue
			}
		}
		u, err := url.Parse(address)
		if err != nil || u.Hostname() == "" {
			continue
		}
		if strings.HasSuffix(u.Host, ":") {
			continue
		}
		warnings = append(warnings, "Would not load: "+address)
		if len(warnings) == 30 {
			break
		}
	}
	return warnings
}

func (s *Service) parse(ctx context.Context, owner kernel.OwnerID, raw json.RawMessage, name string, title *string) (Check, error) {
	var out Check
	var obj map[string]json.RawMessage
	if len(raw) > template.MaxDataBytes || json.Unmarshal(raw, &obj) != nil || obj == nil {
		return out, kernel.Invalid("paste one JSON object up to 256 KB")
	}
	if name != "" {
		obj["name"], _ = json.Marshal(name)
		raw, _ = template.MarshalStored(obj)
	}
	if out.untitled = !setTitle(obj, title); !out.untitled {
		raw, _ = template.MarshalStored(obj)
	}
	raw = media.RedactJSON(raw)
	e := Entry{Group: "yours", Source: "pasted", Version: 1}
	if missingBlockHTML(obj) {
		return out, kernel.Invalid("a block needs html").WithFix(`add "html" with the markup for the block`)
	}
	if obj["html"] != nil {
		b, sample, err := template.BlockSample(raw, 512<<10)
		if err != nil {
			return out, err
		}
		e.Kind, e.Name, e.Title, e.UseFor = "block", b.Name, b.Title, b.UseFor
		e.HTML = string(sample)
		out.Warnings = addressWarnings(b.HTML + " " + b.CSS + " " + b.Script)
		out.Definition = raw
	} else {
		blocks := s.blocks(ctx, owner)
		d, err := template.ParseDefinitionWith(raw, blocks)
		if err != nil {
			return out, err
		}
		e.Kind, e.Name, e.Title, e.UseFor = "template", d.Name, d.Title, d.UseFor
		e.HTML = sampleHTML(d)
		out.Definition, _ = template.MarshalStored(d)
		if err := template.CheckStoredSize(out.Definition); err != nil {
			return out, err
		}
		out.blocks = versionsOf(d, blocks)
	}
	if _, ok := template.Builtin(e.Name); ok || template.Block(e.Name).Valid() || e.Name == "block" {
		return out, kernel.Conflict("%q is a built-in name", e.Name)
	}
	out.Entry = e
	return out, nil
}

func missingBlockHTML(obj map[string]json.RawMessage) bool {
	return obj["html"] == nil && obj["slots"] == nil && (obj["fields"] != nil || obj["sample"] != nil)
}

// CheckPaste validates a proposed definition without saving it. A title that
// is not nil replaces the one in the text.
func (s *Service) CheckPaste(ctx context.Context, owner kernel.OwnerID, text, name string, title *string) Check {
	out, err := s.parse(ctx, owner, json.RawMessage(strings.TrimSpace(text)), name, title)
	if err == nil {
		var h catalogdomain.Head
		h, err = headForSave(ctx, s.repo, owner, out.Entry, 0)
		if err == nil {
			h, out.Entry.Version, _, err = planSave(ctx, s.repo, owner, &out, h, false)
		}
		out.Exists = h.Use != 0
		what := out.Entry.called()
		if err == nil && h.Deleted != 0 {
			out.Warnings = append([]string{fmt.Sprintf("You deleted the %s %s. This waits as version %d until you choose it", out.Entry.Kind, what, out.Entry.Version)}, out.Warnings...)
		} else if err == nil && h.Use != 0 && out.Entry.Version != h.Use && out.Entry.Version != h.Waiting {
			out.Warnings = append([]string{fmt.Sprintf("Replaces your %s %s with version %d", out.Entry.Kind, what, out.Entry.Version)}, out.Warnings...)
		}
	}
	if err != nil {
		out.Problems = []string{err.Error()}
	}
	return out
}

// Make adds a version under the name given in the definition.
func (s *Service) Make(ctx context.Context, owner kernel.OwnerID, source string, raw json.RawMessage) (MakeTemplateOutput, error) {
	return s.Save(ctx, owner, source, raw, "", nil)
}

// Save selects a first version immediately but holds later agent proposals,
// and whatever is added under a name the owner deleted. A name that is not
// empty and a title that is not nil replace the ones in the definition.
func (s *Service) Save(ctx context.Context, owner kernel.OwnerID, source string, raw json.RawMessage, name string, title *string) (MakeTemplateOutput, error) {
	return s.save(ctx, s.repo.Change, owner, source, raw, saveOverrides{name, title})
}

type saveOverrides struct {
	name  string
	title *string
}

type changer func(context.Context, kernel.OwnerID, func(catalogdomain.Writer) error) error

// save is Save in the transaction that change opens.
func (s *Service) save(ctx context.Context, change changer, owner kernel.OwnerID, source string, raw json.RawMessage, overrides saveOverrides) (MakeTemplateOutput, error) {
	var out MakeTemplateOutput
	check, err := s.parse(ctx, owner, raw, overrides.name, overrides.title)
	if err != nil {
		return out, err
	}
	e := check.Entry
	now := s.clock.Now()
	err = change(ctx, owner, func(w catalogdomain.Writer) error {
		h, err := headForSave(ctx, w, owner, e, now.UnixMilli())
		if err != nil {
			return err
		}
		row := &catalogdomain.Stored{Owner: owner, Name: e.Name, Source: source, CreatedAt: now, Definition: check.Definition, Version: 1, Blocks: check.blocks}
		noSpace := s.roomFor(ctx, w, row)
		if e.Kind == "template" && h.Use == 0 && noSpace == nil {
			started, err := w.StartTemplate(ctx, row)
			if err != nil {
				return err
			}
			if started {
				out = MakeTemplateOutput{Kind: e.Kind, Name: e.Name, Version: 1, Created: true}
				return nil
			}
		}
		h, version, existing, err := planSave(ctx, w, owner, &check, h, source == catalogdomain.SourceAgent)
		if err != nil {
			return err
		}
		if existing {
			out = MakeTemplateOutput{Kind: e.Kind, Name: e.Name, Version: version, Waits: version == h.Waiting}
			return nil
		}
		if noSpace != nil {
			return noSpace
		}
		row.Version, row.Definition = version, check.Definition
		row.CreatedAt = notBefore(now, h.Deleted)
		wait := version > 1 && source == catalogdomain.SourceAgent || h.Deleted != 0
		if err = addVersion(ctx, w, h, row, wait); err != nil {
			return err
		}
		if wait {
			h.Waiting = version
		} else {
			h.Use, h.Waiting = version, 0
		}
		out = MakeTemplateOutput{Kind: e.Kind, Name: e.Name, Version: version, Created: version == 1, Waits: wait}
		return w.PutHead(ctx, owner, h)
	})
	return out, err
}

// addVersion saves one more version of the entry h. One that doesn't wait takes
// over from the version in use.
func addVersion(ctx context.Context, w catalogdomain.Writer, h catalogdomain.Head, row *catalogdomain.Stored, waits bool) error {
	if h.Kind != "block" {
		return w.CreateTemplate(ctx, row)
	}
	if row.Version > 1 && !waits {
		if err := keepLooks(ctx, w, row.Owner, h); err != nil {
			return err
		}
	}
	return w.CreateBlock(ctx, row)
}

func builtin(kind, name string) bool {
	_, ok := template.Builtin(name)
	return kind == "template" && ok || kind == "block" && template.Block(name).Valid()
}

// Change selects, discards, removes or restores a catalog entry.
func (s *Service) Change(ctx context.Context, owner kernel.OwnerID, kind, name, action string, version int) error {
	if builtin(kind, name) {
		return kernel.Invalid("built-in items cannot be changed")
	}
	return s.repo.Change(ctx, owner, func(w catalogdomain.Writer) error {
		h, err := w.Head(ctx, owner, kind, name)
		if err != nil {
			return err
		}
		if h.Deleted != 0 && action != "restore" {
			again, err := proposedAgain(ctx, w, owner, h)
			if err != nil {
				return err
			}
			if !again || action == "delete" {
				return kernel.NotFound("item removed")
			}
		}
		before := h
		switch action {
		case "use":
			if h, err = choose(ctx, w, owner, h, version); err != nil {
				return err
			}
		case "discard":
			h.Waiting = 0
		case "delete":
			if h, err = remove(ctx, w, owner, h, s.clock.Now()); err != nil {
				return err
			}
		case "restore":
			h.Deleted = 0
		default:
			return kernel.Invalid("unknown action")
		}
		if err := roomToReturn(ctx, w, owner, before, h); err != nil {
			return err
		}
		return w.PutHead(ctx, owner, h)
	})
}

// choose puts a version in use, also of a deleted entry that was added again.
// Going back to an earlier version leaves the proposal waiting.
func choose(ctx context.Context, w catalogdomain.Writer, owner kernel.OwnerID, h catalogdomain.Head, version int) (catalogdomain.Head, error) {
	rows, err := w.Versions(ctx, owner, h.Kind, h.Name)
	if err != nil {
		return h, err
	}
	if !slices.ContainsFunc(rows, func(r catalogdomain.Stored) bool { return r.Version == version }) {
		return h, kernel.NotFound("no such version")
	}
	if h.Kind == "block" && version != h.Use {
		if err := keepLooks(ctx, w, owner, h); err != nil {
			return h, err
		}
	}
	if version == h.Waiting {
		h.Waiting = 0
	}
	h.Use, h.Deleted = version, 0
	return h, nil
}

// remove marks an entry as deleted after the proposal that waits, so that one
// doesn't read as added again.
func remove(ctx context.Context, w catalogdomain.Writer, owner kernel.OwnerID, h catalogdomain.Head, now time.Time) (catalogdomain.Head, error) {
	h.Deleted = now.UnixMilli()
	again, err := proposedAgain(ctx, w, owner, h)
	if again {
		h.Deleted++
	}
	return h, err
}

// notBefore is now, or the time in milliseconds when that is later.
func notBefore(now time.Time, ms int64) time.Time {
	if now.UnixMilli() < ms {
		return time.UnixMilli(ms)
	}
	return now
}

// Used records which templates and blocks a saved page used.
func (s *Service) Used(ctx context.Context, owner kernel.OwnerID, names []string) error {
	return s.repo.Change(ctx, owner, func(w catalogdomain.Writer) error {
		for _, name := range names {
			if name == template.LayoutName {
				continue
			}
			kind := "template"
			if template.Block(name).Valid() {
				kind = "block"
			}
			h, err := w.Head(ctx, owner, kind, name)
			if kernel.Is(err, kernel.KindNotFound) {
				if builtin(kind, name) {
					h = catalogdomain.Head{Kind: kind, Name: name, Use: 1}
				} else {
					h, err = w.Head(ctx, owner, "block", name)
					if err != nil {
						continue
					}
				}
			} else if err != nil {
				return err
			}
			h.Used = s.clock.Now().UnixMilli()
			if err = w.PutHead(ctx, owner, h); err != nil {
				return err
			}
		}
		return nil
	})
}

// JSON object order and whitespace can change between a paste and a retry.
func sameDefinition(a, b json.RawMessage) bool {
	if bytes.Equal(a, b) {
		return true
	}
	canonical := func(raw json.RawMessage) []byte {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var v any
		if dec.Decode(&v) != nil {
			return nil
		}
		data, _ := json.Marshal(v)
		return data
	}
	return bytes.Equal(canonical(a), canonical(b))
}

// The list of versions holds only metadata. Opening the item and checking for
// a retry need the same two definitions, never all of them.
func currentVersions(ctx context.Context, r catalogdomain.CatalogReader, owner kernel.OwnerID, h catalogdomain.Head) ([]catalogdomain.Stored, error) {
	rows, err := r.Versions(ctx, owner, h.Kind, h.Name)
	if err != nil || len(rows) == 0 {
		return rows, err
	}
	use := h.Use
	if use == 0 {
		use = rows[0].Version
	}
	for i, v := range rows {
		if v.Version != use && v.Version != h.Waiting {
			continue
		}
		row, err := versionAt(ctx, r, owner, h.Kind, h.Name, v.Version)
		if err != nil {
			return nil, err
		}
		rows[i].Definition, rows[i].Blocks = row.Definition, row.Blocks
	}
	return rows, nil
}

// versionAt reads one version with its definition.
func versionAt(ctx context.Context, r catalogdomain.CatalogReader, owner kernel.OwnerID, kind, name string, version int) (*catalogdomain.Stored, error) {
	if kind == "block" {
		return r.GetBlock(ctx, owner, name, version)
	}
	return r.GetTemplate(ctx, owner, name, version)
}

// planSave runs again under the account lock. Only active and waiting
// versions are retries; a discarded version may be proposed again. c takes
// the title in use when it says nothing about one.
func planSave(ctx context.Context, r catalogdomain.CatalogReader, owner kernel.OwnerID, c *Check, h catalogdomain.Head, agent bool) (catalogdomain.Head, int, bool, error) {
	rows, err := currentVersions(ctx, r, owner, h)
	if err != nil {
		return h, 0, false, err
	}
	if len(rows) == 0 {
		return h, 1, false, nil
	}
	if h.Use == 0 {
		h.Use = rows[0].Version
	}
	current := []int{h.Use, h.Waiting}
	if h.Deleted != 0 {
		again, err := proposedAgain(ctx, r, owner, h)
		if err != nil {
			return h, 0, false, err
		}
		if current = nil; again {
			current = []int{h.Waiting}
		}
	}
	if h.Deleted == 0 {
		c.keepTitle(rows, h.Use)
	}
	for _, v := range current {
		for _, row := range rows {
			if row.Version != v || !sameDefinition(row.Definition, c.Definition) {
				continue
			}
			// The same template again takes the blocks now in use.
			if h.Kind == "template" {
				if kept, _ := madeWith(ctx, r, owner, &row).kept(); len(kept) > 0 {
					continue
				}
			}
			return h, v, true, nil
		}
	}
	next := rows[0].Version + 1
	if full(rows, next, agent) {
		return h, 0, false, kernel.Invalid("keep at most %d versions", catalogdomain.MaxVersions)
	}
	return h, next, false, nil
}
