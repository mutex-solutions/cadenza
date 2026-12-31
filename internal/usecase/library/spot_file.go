package library

import (
	"context"
	"fmt"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// diffFiles says which file of a diff a comment on a line is in. It reads
// every diff once.
type diffFiles struct {
	post func(id string) (*Post, error)
	read map[string][]template.DiffLine
}

// diffFiles is for comments on the owner's versions; those in loaded are not
// fetched again.
func (s *Service) diffFiles(ctx context.Context, owner kernel.OwnerID, loaded ...Post) diffFiles {
	fetched := map[string]*Post{}
	return diffFiles{read: map[string][]template.DiffLine{}, post: func(id string) (*Post, error) {
		if i := slices.IndexFunc(loaded, func(p Post) bool { return p.ID == id }); i >= 0 {
			return &loaded[i], nil
		}
		if p := fetched[id]; p != nil {
			return p, nil
		}
		p, err := s.store.GetPost(ctx, owner, id)
		if err == nil {
			fetched[id] = p
		}
		return p, err
	}}
}

// told is spot for an agent, with the version it is on: by the time the agent
// reads it, line 5 of the newest version may be another one. The newest is
// named too, so that no number never has to be read as "the newest".
func (d diffFiles) told(r *Reply) (*Spot, error) {
	at, err := d.spot(r)
	if err != nil || at == nil {
		return at, err
	}
	s := *at
	s.Version = 0
	p, err := d.post(r.PostID)
	if err == nil {
		s.Version = p.version()
	} else if !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	return &s, nil
}

// spot is where r points, with the file its line is in: as the app said, if the
// diff has it. Older apps say none, and it is named where only one fits.
func (d diffFiles) spot(r *Reply) (*Spot, error) {
	if r.Spot == nil || r.Spot.Line == 0 && r.Spot.File == "" {
		return r.Spot, nil
	}
	s := *r.Spot
	key := fmt.Sprintln(r.PostID, s.Attachment, s.Block)
	lines, ok := d.read[key]
	if !ok {
		p, err := d.post(r.PostID)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return nil, err
		}
		if err == nil && s.Attachment >= 0 && s.Attachment < len(p.Attachments) {
			lines = template.DiffLines(p.Attachments[s.Attachment].View, s.Block)
		}
		d.read[key] = lines
	}
	s.File = template.DiffFileOf(lines, template.DiffLine{File: s.File, Line: s.Line, Old: s.Side == "old", Text: s.Quote})
	return &s, nil
}
