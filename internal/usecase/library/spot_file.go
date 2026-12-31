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
	return diffFiles{read: map[string][]template.DiffLine{}, post: func(id string) (*Post, error) {
		if i := slices.IndexFunc(loaded, func(p Post) bool { return p.ID == id }); i >= 0 {
			return &loaded[i], nil
		}
		return s.store.GetPost(ctx, owner, id)
	}}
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
