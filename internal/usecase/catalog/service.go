package catalog

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Service lists, shows, creates and checks templates. It implements
// library.Templates.
type Service struct {
	repo   catalogdomain.Repo
	render template.Renderer
	clock  kernel.Clock
	seen   summaries
	quota  Quota
}

// Quota holds each account to its storage limit; the account context
// implements it.
type Quota interface {
	// StorageLimit is the most bytes the account may store; 0 for no limit.
	StorageLimit(owner kernel.OwnerID) int64
	// AllowDefinition refuses a new version of add bytes that doesn't fit
	// beside the used ones.
	AllowDefinition(owner kernel.OwnerID, used, add int64) error
}

// UseQuota checks each new version against q.
func (s *Service) UseQuota(q Quota) { s.quota = q }

// NewService returns the template catalog service over its ports.
func NewService(repo catalogdomain.Repo, render template.Renderer, clock kernel.Clock) *Service {
	return &Service{repo: repo, render: render, clock: clock}
}

var _ library.Templates = (*Service)(nil)

// Lookup finds a template: built-ins first (their names are reserved), then
// the owner's custom templates. Version 0 means the version in use.
func (s *Service) Lookup(ctx context.Context, owner kernel.OwnerID, name string, version int) (template.Definition, string, error) {
	d, source, _, err := s.lookup(ctx, owner, name, version)
	return d, source, err
}

// lookup is Lookup that also gives the blocks of a custom template.
func (s *Service) lookup(ctx context.Context, owner kernel.OwnerID, name string, version int) (template.Definition, string, *madeBlocks, error) {
	if d, ok := template.Builtin(name); ok {
		if version != 0 && version != template.BuiltinVersion {
			return template.Definition{}, "", nil, kernel.NotFound("template %s has no version %d", name, version).WithFix("leave the version out to use the latest")
		}
		return d, catalogdomain.SourceBuiltin, nil, nil
	}
	h, err := s.repo.Head(ctx, owner, "template", name)
	var st *catalogdomain.Stored
	if err == nil && h.Deleted != 0 {
		return template.Definition{}, "", nil, kernel.NotFound("no template named %q", name)
	}
	if err == nil && version == 0 {
		version = h.Use
	}
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return template.Definition{}, "", nil, err
	}
	if version == 0 {
		st, err = s.repo.LatestTemplate(ctx, owner, name)
	} else {
		st, err = s.repo.GetTemplate(ctx, owner, name, version)
	}
	if kernel.Is(err, kernel.KindNotFound) {
		return template.Definition{}, "", nil, kernel.NotFound("no template named %q", name).WithFix("run `cadenza templates` to list them, or post the file itself: `cadenza post --title \"…\" report.md`")
	}
	if err != nil {
		return template.Definition{}, "", nil, err
	}
	made := madeWith(ctx, s.repo, owner, st)
	d, err := template.StoredDefinition(st.Definition, made.find)
	if err != nil {
		return template.Definition{}, "", nil, err
	}
	d.Version = st.Version
	return d, st.Source, made, nil
}

// Check validates filled template data and renders it for the apps.
func (s *Service) Check(ctx context.Context, owner kernel.OwnerID, name string, version int, data json.RawMessage) (library.Checked, error) {
	if version > 0 {
		if h, err := s.repo.Head(ctx, owner, "template", name); err == nil && version != h.Use {
			return library.Checked{}, kernel.Invalid("use the active template version")
		} else if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return library.Checked{}, err
		}
	}
	return s.check(ctx, owner, name, version, data, s.render)
}

// Fill is Check for a page a person fills in, with the version in use: each
// line typed is a line read.
func (s *Service) Fill(ctx context.Context, owner kernel.OwnerID, name string, data json.RawMessage) (library.Checked, error) {
	return s.check(ctx, owner, name, 0, data, template.Typed(s.render, nil))
}

func (s *Service) check(ctx context.Context, owner kernel.OwnerID, name string, version int, data json.RawMessage, r template.Renderer) (library.Checked, error) {
	data = media.RedactJSON(data)
	if name == template.LayoutName {
		return s.checkLayout(ctx, owner, version, data, r)
	}
	d, _, err := s.Lookup(ctx, owner, name, version)
	// The web form sends the value directly. The phone names the slot.
	if template.Block(name).Valid() && version == 0 {
		var slots map[string]json.RawMessage
		_ = json.Unmarshal(data, &slots)
		if name != "code" || slots["code"] != nil || slots["value"] != nil {
			if slots["value"] == nil {
				wrapped, e := json.Marshal(map[string]json.RawMessage{"value": data})
				if e != nil {
					return library.Checked{}, kernel.Invalid("check the block value")
				}
				data = wrapped
			}
			d = blockDefinition(name)
			err = nil
		}
	}
	if kernel.Is(err, kernel.KindNotFound) {
		blocks := s.blocks(ctx, owner)
		if _, v, ok := blocks(name); ok && (version == 0 || version == v) {
			d = template.SingleBlock(name, v, blocks)
			err = nil
		}
	}
	if err != nil {
		return library.Checked{}, err
	}
	return s.renderKept(ctx, owner, d, data, r)
}

// renderKept fills a template with the block versions it keeps, or with those
// in use when the data only fits them: an older app or CLI shows their fields.
func (s *Service) renderKept(ctx context.Context, owner kernel.OwnerID, d template.Definition, data json.RawMessage, r template.Renderer) (library.Checked, error) {
	out, err := s.renderPage(d, data, r)
	if kernel.Is(err, kernel.KindInvalid) {
		if now, e := s.renderPage(d.WithBlocks(s.blocks(ctx, owner)), data, r); e == nil {
			return now, nil
		}
	}
	return out, err
}

func (s *Service) renderPage(d template.Definition, data json.RawMessage, r template.Renderer) (library.Checked, error) {
	post, err := d.RenderPost(data, r)
	if err != nil {
		return library.Checked{}, err
	}
	out := library.Checked{Version: d.Version, HTML: post.HTML, Files: post.Files, View: post.View, Review: d.Review, Pages: len(d.Pages) > 0}
	if post.Question != "" {
		out.Question = &library.TemplateQuestion{Text: post.Question, Choices: post.Choices}
	}
	return out, nil
}

// checkLayout validates and renders pages an agent laid out with no template.
func (s *Service) checkLayout(ctx context.Context, owner kernel.OwnerID, version int, data json.RawMessage, r template.Renderer) (library.Checked, error) {
	if version != 0 && version != template.LayoutVersion {
		return library.Checked{}, kernel.Invalid("pages have no version %d", version).WithFix("leave the version out")
	}
	return s.layoutWith(data, s.blocks(ctx, owner), r)
}

func (s *Service) layoutWith(data json.RawMessage, blocks template.BlockLookup, r template.Renderer) (library.Checked, error) {
	l, err := template.ParseLayoutWith(data, blocks)
	if err != nil {
		return library.Checked{}, err
	}
	post, err := l.RenderPost(r)
	if err != nil {
		return library.Checked{}, err
	}
	return library.Checked{Version: template.LayoutVersion, HTML: post.HTML, Files: post.Files, View: post.View, Pages: true}, nil
}

// Refill uses only the versions recorded in a page the owner already has, or
// the one in use for a version that never was.
// A newly filled slot still needs an active block. A person fills it in: what
// they type keeps its lines, and what they leave stays as it was drawn.
func (s *Service) Refill(ctx context.Context, owner kernel.OwnerID, old library.Attachment, data json.RawMessage) (library.Checked, error) {
	r := template.Typed(s.render, old.View)
	pins := map[string]int{}
	for _, f := range template.ViewFiles(old.View) {
		if f.Block != nil {
			pins[f.Block.Name] = f.Block.Version
		}
	}
	if err := s.dropUnchosen(ctx, owner, pins); err != nil {
		return library.Checked{}, err
	}
	if len(pins) == 0 || template.Block(old.Template).Valid() {
		return s.check(ctx, owner, old.Template, 0, data, r)
	}
	blocks := s.pinnedBlocks(ctx, owner, pins)
	if old.Template == template.LayoutName {
		return s.layoutWith(data, blocks, r)
	}
	if v, ok := pins[old.Template]; ok {
		return s.renderPage(template.SingleBlock(old.Template, v, blocks), data, r)
	}
	if d, ok := template.Builtin(old.Template); ok {
		return s.renderPage(d, data, r)
	}
	row, err := s.repo.GetTemplate(ctx, owner, old.Template, old.Version)
	if err != nil {
		return library.Checked{}, err
	}
	// The page may hold other versions than the example was made for.
	d, err := template.StoredDefinition(row.Definition, anyBlock)
	if err != nil {
		return library.Checked{}, err
	}
	d.Version = row.Version
	made := madeWith(ctx, s.repo, owner, row)
	return s.renderPage(d.WithBlocks(func(name string) (*template.CustomBlock, int, bool) {
		if pins[name] > 0 {
			return blocks(name)
		}
		return made.find(name)
	}), data, r)
}

// dropUnchosen takes out of pins the versions the owner never put into use: an
// imported page can name one.
func (s *Service) dropUnchosen(ctx context.Context, owner kernel.OwnerID, pins map[string]int) error {
	for name, version := range pins {
		h, err := s.repo.Head(ctx, owner, "block", name)
		if err == nil && h.Use == version {
			continue
		}
		var row *catalogdomain.Stored
		if err == nil {
			row, err = s.repo.GetBlock(ctx, owner, name, version)
		}
		switch {
		case kernel.Is(err, kernel.KindNotFound): // the page's block is gone, as before
		case err != nil:
			return err
		case !wasInUse(h, *row):
			delete(pins, name)
		}
	}
	return nil
}

// CheckBlockFile checks a new note attachment, not an agent's choice of
// version. The active version may have changed since the file was filled.
func (s *Service) CheckBlockFile(ctx context.Context, r catalogdomain.BlockReader, owner kernel.OwnerID, b media.BlockUse) (library.Checked, error) {
	h, err := r.Head(ctx, owner, "block", b.Name)
	if err != nil {
		return library.Checked{}, err
	}
	if b.Version <= 0 || h.Waiting == b.Version || h.Deleted != 0 {
		return library.Checked{}, kernel.NotFound("choose a saved block version")
	}
	row, err := r.GetBlock(ctx, owner, b.Name, b.Version)
	if err != nil {
		return library.Checked{}, err
	}
	// The first version and owner pastes go straight into use. A later
	// agent proposal must have been selected, not merely superseded.
	if h.Use != b.Version && !chosen(*row) {
		return library.Checked{}, kernel.NotFound("choose a saved block version")
	}
	block, err := template.StoredBlock(b.Name, row.Definition)
	if err != nil {
		return library.Checked{}, err
	}
	blocks := func(name string) (*template.CustomBlock, int, bool) { return &block, b.Version, name == b.Name }
	return s.renderPage(template.SingleBlock(b.Name, b.Version, blocks), media.RedactJSON(b.Data), s.render)
}
