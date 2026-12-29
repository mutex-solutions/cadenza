package catalog

import (
	"context"
	"encoding/json"
	"html"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/template"
)

func group(name string) string {
	switch name {
	case "ui-change", "feature-demo", "bug-fix", "code-change", "release-notes":
		return "changes"
	case "options", "plan", "decision", "design-review":
		return "decisions"
	case "code", "note", "web-page":
		return "pages"
	}
	return "reports"
}

// List shows agents only the versions in use.
func (s *Service) List(ctx context.Context, owner kernel.OwnerID) (TemplateList, error) {
	out := TemplateList{Templates: []TemplateSummary{}}
	for _, d := range template.Builtins() {
		out.Templates = append(out.Templates, TemplateSummary{Name: d.Name, Version: 1, Kind: "template", Group: group(d.Name), UseFor: d.UseFor, Source: "builtin"})
	}
	heads, err := s.repo.Heads(ctx, owner)
	if err != nil {
		return out, err
	}
	inUse := blocksInUse(heads)
	for _, h := range heads {
		if h.Deleted != 0 || builtin(h.Kind, h.Name) {
			continue
		}
		v, err := s.entry(ctx, owner, h, inUse, false)
		if kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindInvalid) {
			continue
		}
		if err != nil {
			return out, err
		}
		out.Templates = append(out.Templates, TemplateSummary{Name: v.Name, Title: v.Title, Kind: v.Kind, Group: v.Group, Version: v.Version, Source: v.Source, UseFor: v.UseFor})
	}
	return out, nil
}

// Get returns the active definition, or the author guide for block. It names
// the version that waits, also when the owner deleted the ones before it.
func (s *Service) Get(ctx context.Context, owner kernel.OwnerID, name string) (TemplateInfo, error) {
	info, err := s.active(ctx, owner, name)
	if info.Source == "builtin" || err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return info, err
	}
	for _, kind := range []string{"template", "block"} {
		h, herr := s.repo.Head(ctx, owner, kind, name)
		if kernel.Is(herr, kernel.KindNotFound) {
			continue
		}
		if herr != nil {
			return TemplateInfo{}, herr
		}
		if err == nil {
			info.Waiting = h.Waiting
			return info, nil
		}
		again, aerr := proposedAgain(ctx, s.repo, owner, h)
		if aerr != nil {
			return TemplateInfo{}, aerr
		}
		if again {
			return TemplateInfo{}, kernel.NotFound("%s %q waits as version %d until your human chooses it in Templates; until then posts can't use it", kind, name, h.Waiting).
				WithFix("tell your human if a post needs it, or use another template")
		}
	}
	return info, err
}

func (s *Service) active(ctx context.Context, owner kernel.OwnerID, name string) (TemplateInfo, error) {
	if name == "block" {
		info := TemplateInfo{Name: name, Kind: "block", Source: "builtin", Version: 1, Guide: `Use add-template with name, fields, html and sample, and a title if you like: what people read, in any language. Fields: text, long, date, number, choice, link, picture or list of fields. Put {{field}} in text, {{#rows}}...{{/rows}} for a list, {{^field}}...{{/field}} when empty. Optional css and script. Read JSON from cz-data. No network.`, Example: json.RawMessage(`{"name":"week-card","fields":[{"name":"title","type":"text"}],"html":"<b>{{title}}</b>","sample":{"title":"Week"}}`)}
		info.Definition, _ = json.Marshal(map[string]any{"guide": info.Guide, "example": info.Example})
		return info, nil
	}
	if b, v, ok := s.blocks(ctx, owner)(name); ok {
		title := b.Title
		b.Title = "" // it stands beside the definition
		raw, _ := json.Marshal(b)
		r, err := s.repo.GetBlock(ctx, owner, name, v)
		if err != nil {
			return TemplateInfo{}, err
		}
		return TemplateInfo{Name: name, Title: title, Version: v, Kind: "block", Group: "yours", Definition: raw, Guide: b.Guide, Example: b.Sample, Source: r.Source}, nil
	}
	d, source, made, err := s.lookup(ctx, owner, name, 0)
	if err != nil {
		return TemplateInfo{}, err
	}
	title := d.Title
	d.Title = ""
	raw, _ := json.Marshal(d)
	g := "yours"
	if source == "builtin" {
		g = group(name)
	}
	info := TemplateInfo{Name: name, Title: title, Version: d.Version, Kind: "template", Group: g, Source: source, Definition: raw, Guide: d.Guide, Example: d.Example}
	if made != nil {
		kept, definitions := made.kept()
		for i, b := range kept {
			info.Blocks = append(info.Blocks, TemplateBlock{Name: b.Name, Version: b.Version, Definition: blockFields(definitions[i])})
		}
	}
	return info, nil
}

// blocksInUse says which blocks the owner has, for a list of templates.
func blocksInUse(heads []catalogdomain.Head) func(string) bool {
	names := map[string]bool{}
	for _, h := range heads {
		if h.Kind == "block" && h.Deleted == 0 {
			names[h.Name] = true
		}
	}
	return func(name string) bool { return names[name] }
}

// entry describes one of the owner's items. A deleted one is not found, unless
// it was added again and waits for the owner's choice. inUse says whether the
// owner has a block.
func (s *Service) entry(ctx context.Context, owner kernel.OwnerID, h catalogdomain.Head, inUse func(string) bool, sample bool) (Entry, error) {
	e := Entry{Name: h.Name, Kind: h.Kind, Version: h.Use, WaitingVersion: h.Waiting, Group: "yours"}
	if h.Deleted != 0 {
		again, err := proposedAgain(ctx, s.repo, owner, h)
		if err != nil {
			return e, err
		}
		if !again {
			return e, kernel.NotFound("item not found")
		}
	}
	sum, html, err := s.summary(ctx, owner, h, sample)
	if err != nil {
		return e, err
	}
	if sum.invalid {
		return e, kernel.Invalid("invalid stored %s", h.Kind)
	}
	e.Source, e.Title, e.UseFor, e.HTML = sum.source, sum.title, sum.useFor, html
	for _, name := range sum.blocks {
		if !inUse(name) {
			e.Missing = name
			break
		}
	}
	if h.Deleted != 0 {
		// Missing keeps it out of every picker, also in older apps.
		e.Missing = h.Name
	}
	return e, nil
}

// Browse lists the owner's entries alongside built-in blocks and templates.
func (s *Service) Browse(ctx context.Context, owner kernel.OwnerID, q Query) (List, error) {
	out := List{Items: []Entry{}, Recent: []Entry{}}
	if err := kernel.CheckChars("q", q.Q, 200); err != nil {
		return out, err
	}
	words := searchWords(q.Q)
	heads, err := s.repo.Heads(ctx, owner)
	if err != nil {
		return out, err
	}
	left := 1 << 20
	byName := map[string]Entry{}
	add := func(e Entry) {
		if !q.matches(e, words) {
			return
		}
		e = listSample(e, &left)
		byName[e.Kind+":"+e.Name] = e
		out.Items = append(out.Items, e)
	}
	inUse := blocksInUse(heads)
	for _, h := range heads {
		if builtin(h.Kind, h.Name) {
			continue
		}
		e, err := s.entry(ctx, owner, h, inUse, left > 0)
		if kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindInvalid) {
			continue
		}
		if err != nil {
			return out, err
		}
		add(e)
	}
	for _, d := range template.Builtins() {
		add(Entry{Kind: "template", Name: d.Name, Version: 1, Source: "builtin", Group: group(d.Name), UseFor: d.UseFor, HTML: sampleHTML(d)})
	}
	for _, b := range template.Blocks() {
		add(Entry{Kind: "block", Name: string(b), Version: 1, Source: "builtin", Group: "blocks", HTML: sampleHTML(blockDefinition(string(b)))})
	}
	for _, h := range heads {
		if h.Used == 0 || len(out.Recent) == 6 {
			break
		}
		if e, ok := byName[h.Kind+":"+h.Name]; ok {
			out.Recent = append(out.Recent, listSample(e, &left))
		}
	}
	return out, nil
}

// Count recent cards again and bound the size after JSON escaping.
func listSample(e Entry, left *int) Entry {
	if len(e.HTML) > min(*left, 8<<10) {
		e.HTML = ""
	} else if encoded, _ := json.Marshal(e.HTML); len(encoded) > 16<<10 {
		e.HTML = ""
	}
	*left -= len(e.HTML)
	return e
}

// maxUsedIn is how many of the artifacts that use an entry its page lists.
const maxUsedIn = 100

// Item opens a catalog entry with its history and uses.
func (s *Service) Item(ctx context.Context, owner kernel.OwnerID, kind, name string) (Item, error) {
	out := Item{UsedIn: []Thread{}, Versions: []Version{}}
	if builtin(kind, name) {
		out.Entry = Entry{Kind: kind, Name: name, Group: "blocks", Version: 1, Source: "builtin"}
		if kind == "block" {
			d := blockDefinition(name)
			out.Definition, _ = json.Marshal(d)
			out.Entry.HTML = sampleHTML(d)
		} else {
			d, _ := template.Builtin(name)
			out.Definition, _ = json.Marshal(d)
			out.Entry.Group = group(name)
			out.Entry.UseFor = d.UseFor
			out.Entry.HTML = sampleHTML(d)
		}
	} else {
		h, err := s.repo.Head(ctx, owner, kind, name)
		if err != nil {
			return out, kernel.NotFound("item not found")
		}
		out.Entry, err = s.entry(ctx, owner, h, func(block string) bool {
			b, err := s.repo.Head(ctx, owner, "block", block)
			return err == nil && b.Deleted == 0
		}, true)
		if err != nil {
			return out, err
		}
		rows, err := currentVersions(ctx, s.repo, owner, h)
		if err != nil {
			return out, err
		}
		for _, v := range rows {
			v.Definition = template.ShownDefinition(v.Definition)
			out.Versions = append(out.Versions, Version{Version: v.Version, CreatedAt: v.CreatedAt.UTC().Format(time.RFC3339), Source: v.Source, Definition: v.Definition})
			if v.Version == h.Use {
				out.Definition = v.Definition
				if kind == "template" {
					made := madeWith(ctx, s.repo, owner, &v)
					out.Blocks, _ = made.kept()
					out.Titles = made.titles()
				}
				// A missing preview must not prevent opening an older version.
				if kind == "block" {
					var b template.CustomBlock
					if json.Unmarshal(v.Definition, &b) == nil {
						page, _ := template.Fill(b, b.Sample)
						out.Entry.HTML = string(page)
					}
				}
			}
		}
	}
	threads, err := s.repo.Threads(ctx, owner, name, maxUsedIn+1)
	if len(threads) > maxUsedIn {
		threads, out.UsedInMore = threads[:maxUsedIn], true
	}
	byTitle := make(map[string]string, len(threads))
	for _, v := range threads {
		byTitle[v.ID] = searchtext.Plain(v.Title)
	}
	slices.SortStableFunc(threads, func(a, b catalogdomain.Thread) int { return strings.Compare(byTitle[a.ID], byTitle[b.ID]) })
	for _, v := range threads {
		out.UsedIn = append(out.UsedIn, Thread(v))
	}
	return out, err
}

// ItemWithVersion includes the definition of one earlier version on request.
func (s *Service) ItemWithVersion(ctx context.Context, owner kernel.OwnerID, kind, name string, version int64) (Item, error) {
	out, err := s.Item(ctx, owner, kind, name)
	if err != nil || version == 0 {
		return out, err
	}
	if int64(out.Entry.Version) == version {
		return out, nil
	}
	for i, v := range out.Versions {
		if int64(v.Version) != version {
			continue
		}
		if v.Definition == nil {
			row, err := versionAt(ctx, s.repo, owner, kind, name, v.Version)
			if err != nil {
				return out, err
			}
			out.Versions[i].Definition = template.ShownDefinition(row.Definition)
		}
		return out, nil
	}
	return out, kernel.NotFound("no such version")
}

func blockDefinition(name string) template.Definition {
	example, _ := json.Marshal(map[string]json.RawMessage{"value": json.RawMessage(template.Block(name).Shape())})
	return template.Definition{Name: name, Version: 1, Example: example, Slots: []template.Slot{{Name: "value", Block: template.Block(name), Required: true}}}
}

func searchWords(q string) []string {
	words := searchtext.Words(q)
	if len(words) == 0 {
		words = strings.Fields(searchtext.Lower(q))
	}
	return words
}

func (q Query) matches(e Entry, words []string) bool {
	return (q.Kind == "" || e.Kind == q.Kind) && (q.Group == "" || q.Group == e.Group) && textHas(e.Title+" "+e.Name+" "+e.UseFor, words)
}

// textHas is whether a text has every word of a search, each as any part of
// it: the rule of the apps (textHas in client/packages/app-state).
func textHas(text string, words []string) bool {
	name := searchtext.Name(text)
	return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(name, w) })
}

// Samples show the example, not the last page. File paths in a local
// example are labels only, never URLs or HTML.
func sampleHTML(d template.Definition) string {
	var data map[string]json.RawMessage
	if json.Unmarshal(d.Example, &data) != nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<style>body{font:14px system-ui;overflow-wrap:anywhere}section{margin:0 0 1em;white-space:pre-wrap}</style>`)
	for _, s := range d.Slots {
		raw, ok := data[s.Name]
		if !ok {
			continue
		}
		var value string
		if json.Unmarshal(raw, &value) != nil {
			value = string(raw)
		}
		b.WriteString("<section><b>" + html.EscapeString(template.PartTitle(s.Name, s.Label, s.Block, "")) + "</b><br>" + html.EscapeString(value) + "</section>")
	}
	return b.String()
}
