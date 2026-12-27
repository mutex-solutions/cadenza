package library

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

type generatedBlock struct {
	ref  media.FileRef
	page string
}

func (s *Service) storeBlock(ctx context.Context, owner kernel.OwnerID, g generatedBlock) error {
	return s.files.WriteGenerated(ctx, owner, g.ref, []byte(g.page), func(record files.RecordFiles) error {
		return s.store.InTx(ctx, func(r Repo) error { return record(ctx, r) })
	})
}

func (s *Service) used(ctx context.Context, owner kernel.OwnerID, name string, view json.RawMessage) {
	if c, ok := s.templates.(interface {
		Used(context.Context, kernel.OwnerID, []string) error
	}); ok {
		names := []string{name}
		for _, f := range template.ViewFiles(view) {
			if f.Block != nil && !slices.Contains(names, f.Block.Name) {
				names = append(names, f.Block.Name)
			}
		}
		_ = c.Used(ctx, owner, names)
	}
}

func (s *Service) page(ctx context.Context, owner kernel.OwnerID, name string, data json.RawMessage, previous *Attachment) (Attachment, error) {
	data = media.RedactJSON(data)
	var tc Checked
	var err error
	form, ok := s.templates.(interface {
		Fill(context.Context, kernel.OwnerID, string, json.RawMessage) (Checked, error)
		Refill(context.Context, kernel.OwnerID, Attachment, json.RawMessage) (Checked, error)
	})
	switch {
	case ok && previous != nil:
		tc, err = form.Refill(ctx, owner, *previous, data)
	case ok:
		tc, err = form.Fill(ctx, owner, name, data)
	default:
		tc, err = s.templates.Check(ctx, owner, name, 0, data)
	}
	if err != nil {
		return Attachment{}, err
	}
	var uploads []media.FileRef
	var generated []generatedBlock
	for _, ref := range tc.Files {
		if page, ok := tc.HTML[ref.SHA256]; ok && ref.Block != nil {
			generated = append(generated, generatedBlock{ref, page})
			uploads = append(uploads, ref.Related()...)
		} else {
			uploads = append(uploads, ref)
		}
	}
	if err := s.files.Confirm(ctx, owner, withPreviews(uploads)); err != nil {
		return Attachment{}, err
	}
	for _, g := range generated {
		if err := s.storeBlock(ctx, owner, g); err != nil {
			return Attachment{}, err
		}
	}
	return Attachment{Template: name, Version: tc.Version, Data: data, View: tc.View}, nil
}

// A draft can keep a filled block even after its definition is removed.
// A matching file hash alone says nothing about the fields or pictures.
func (s *Service) checkDraftBlocks(ctx context.Context, r Repo, to draftSave) error {
	owner, id := to.draft.Owner, to.draft.ArtifactID
	// Undo may restore a file missing from the draft but still in its latest version.
	added := newBlockFiles(to.draft.Files, to.previous)
	if id != "" && len(added) > 0 {
		latest, err := r.LatestPost(ctx, owner, id)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		if err == nil {
			added = newBlockFiles(added, attachedFiles(*latest))
		}
	}
	return s.checkBlockEchoes(ctx, r, owner, added)
}

func newBlockFiles(refs, known []media.FileRef) []media.FileRef {
	var added []media.FileRef
	for _, f := range refs {
		if f.Block != nil && !slices.ContainsFunc(known, func(old media.FileRef) bool { return sameBlockFile(old, f) }) {
			added = append(added, f)
		}
	}
	return added
}

// Separate reads of the same file give its block distinct pointers.
func equalFile(a, b media.FileRef) bool {
	return a == b || a.Name == b.Name && sameBlockFile(a, b)
}

func sameBlockFile(old, current media.FileRef) bool {
	a, b := old.Block, current.Block
	old.Block, current.Block = nil, nil
	old.Name = current.Name
	return old == current && a != nil && b != nil && a.Name == b.Name && a.Version == b.Version &&
		bytes.Equal(a.Data, b.Data) && slices.Equal(a.Pictures, b.Pictures)
}

// A note can echo a file from FillBlock. Rebuild the record instead of
// accepting a caller's account of the page or its pictures.
func (s *Service) checkBlockEchoes(ctx context.Context, r catalogdomain.BlockReader, owner kernel.OwnerID, refs []media.FileRef) error {
	for _, f := range refs {
		b := f.Block
		if b == nil {
			continue
		}
		if !template.CustomName(b.Name) {
			return kernel.Invalid("invalid block name")
		}
		catalog, ok := s.templates.(interface {
			CheckBlockFile(context.Context, catalogdomain.BlockReader, kernel.OwnerID, media.BlockUse) (Checked, error)
		})
		if !ok {
			return kernel.Invalid("choose a filled block")
		}
		checked, err := catalog.CheckBlockFile(ctx, r, owner, *b)
		if err != nil {
			return err
		}
		if len(checked.Files) != 1 {
			return kernel.Invalid("choose a filled block")
		}
		want := checked.Files[0]
		if want.Block == nil || want.Block.Name != b.Name || want.Block.Version != b.Version || want.SHA256 != f.SHA256 || want.Size != f.Size || !slices.Equal(want.Block.Pictures, b.Pictures) {
			return kernel.Invalid("the block has changed; fill it again")
		}
	}
	return nil
}

// FillBlock stores a self-contained page for insertion into a note.
func (s *Service) FillBlock(ctx context.Context, owner kernel.OwnerID, name string, data json.RawMessage) (media.FileRef, error) {
	at, err := s.page(ctx, owner, name, data, nil)
	if err != nil {
		return media.FileRef{}, err
	}
	refs := template.ViewFiles(at.View)
	if len(refs) != 1 || refs[0].Block == nil || refs[0].Block.Name != name {
		return media.FileRef{}, kernel.Invalid("choose a block")
	}
	s.used(ctx, owner, name, at.View)
	return refs[0], nil
}

// NewPage creates a filled page with the same access choices as uploads.
func (s *Service) NewPage(ctx context.Context, owner kernel.OwnerID, up UploadArtifactInput, name string, data json.RawMessage) (PublishOutput, error) {
	at, err := s.page(ctx, owner, name, data, nil)
	if err != nil {
		return PublishOutput{}, err
	}
	up.Files = template.ViewFiles(at.View)
	if up.Title == "" {
		up.Title = name
	}
	out, err := s.upload(ctx, owner, up, nil, &at)
	if err == nil {
		s.used(ctx, owner, name, at.View)
	}
	return out, err
}

// PageChange names the version being edited and the new data or addition.
type PageChange struct {
	BaseVersion int
	Data        json.RawMessage
	Block       string
	At          int
	Add         bool
}

// SavePage appends a version by the owner, including on an agent's page.
func (s *Service) SavePage(ctx context.Context, owner kernel.OwnerID, id string, in PageChange) (NoteSaved, error) {
	var out NoteSaved
	t, err := s.store.GetThread(ctx, owner, id)
	if err != nil {
		return out, err
	}
	if t.Kind != librarydomain.KindPage && t.Kind != librarydomain.KindPost {
		return out, kernel.NotFound("not a page")
	}
	old, err := s.store.LatestPost(ctx, owner, id)
	if err != nil {
		return out, err
	}
	if in.BaseVersion != old.Seq {
		return out, kernel.Conflict("a newer version is ready")
	}
	if len(old.Attachments) == 0 || old.Attachments[0].Template == "" {
		return out, kernel.Invalid("choose a page")
	}
	previous := &old.Attachments[0]
	name := previous.Template
	if in.Add {
		name = in.Block
		previous = nil
	}
	at, err := s.page(ctx, owner, name, in.Data, previous)
	if err != nil {
		return out, err
	}
	view, err := template.EditView(old.Attachments[0].View, at.View, in.Add, in.At)
	if err != nil {
		return out, err
	}
	if !in.Add {
		old.Attachments[0] = at
	}
	old.Attachments[0].View = view
	out, err = s.commitPage(ctx, owner, id, in.BaseVersion, old)
	if err == nil {
		s.used(ctx, owner, name, at.View)
	}
	return out, err
}

func (s *Service) commitPage(ctx context.Context, owner kernel.OwnerID, id string, base int, old *Post) (NoteSaved, error) {
	var out NoteSaved
	refs := withPreviews(postFiles(*old))
	x := own(owner, id)
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		w, err := holdToPutBack(ctx, r, x)
		if err != nil {
			return err
		}
		if w.t.Version() != base {
			return kernel.Conflict("a newer version is ready")
		}
		now := s.clock.Now()
		if err := ownerAtRest(ctx, r, w, now); err != nil {
			return err
		}
		if err := s.countVersion(ctx, r, x, old.Summary, now); err != nil {
			return err
		}
		seq, err := w.t.PutBack(w.t.Title, now)
		if err != nil {
			return err
		}
		if err = r.UpdateThread(ctx, w.t); err != nil {
			return err
		}
		post := &Post{ID: kernel.NewID("p"), Seq: seq, Title: w.t.Title, Author: x.author(), Lang: old.Lang, Summary: old.Summary, SummaryHTML: old.SummaryHTML, Attachments: old.Attachments, CreatedAt: now}
		if err = rec.addOwnerPost(ctx, w.t, post, refs, ByPerson(owner)); err != nil {
			return err
		}
		out = NoteSaved{ArtifactID: id, PostID: post.ID, Version: seq}
		return s.followVersion(ctx, r, rec, w.t, post, now)
	})
	return out, err
}

// Mark the entries in the post transaction. Only the usage time changes, never
// a version the owner may have selected since the post was prepared.
func markPostUsed(ctx context.Context, r Repo, p *Post) error {
	seen := map[string]bool{}
	mark := func(kind, name string) error {
		if seen[name] {
			return nil
		}
		seen[name] = true
		return r.MarkCatalogUsed(ctx, p.Owner, kind, name, p.CreatedAt)
	}
	for _, at := range p.Attachments {
		if at.Template == "" {
			continue
		}
		for _, f := range template.ViewFiles(at.View) {
			if f.Block != nil {
				if err := mark("block", f.Block.Name); err != nil {
					return err
				}
			}
		}
		if at.Template != template.LayoutName {
			kind := "template"
			if template.Block(at.Template).Valid() {
				kind = "block"
			}
			if err := mark(kind, at.Template); err != nil {
				return err
			}
		}
	}
	return nil
}
