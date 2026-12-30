package sharing

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Authors are the people who wrote in the artifact beside its owner, as the
// caller of x sees them: with their handle and what tells them from somebody
// the caller knows. Only the owner gets their ids.
func (s *Service) Authors(ctx context.Context, x library.Reach, v library.ThreadView) (map[kernel.OwnerID]Person, error) {
	if x.Agent() {
		return nil, missingShare()
	}
	out := map[kernel.OwnerID]Person{}
	var ids []kernel.OwnerID
	for i := range v.Posts {
		ids = append(ids, v.Posts[i].AuthorID)
	}
	for i := range v.Replies {
		ids = append(ids, v.Replies[i].AuthorID)
	}
	var who *viewer
	for _, id := range ids {
		if _, ok := out[id]; ok || id == "" {
			continue
		}
		if id == library.AnonymousAuthor {
			out[id] = Person{Name: "Someone"}
			continue
		}
		var err error
		if who == nil {
			if who, err = s.viewer(ctx, x.Caller()); err != nil {
				return nil, err
			}
		}
		p, err := s.person(ctx, id, who)
		if err != nil {
			return nil, err
		}
		if !x.Owned() {
			p.ID = ""
		}
		out[id] = p
	}
	return out, nil
}

// OwnerHandle is the owner's handle as the caller of x sees it, for the
// comments of the owner's agents: "" when v has none, or the owner no handle.
func (s *Service) OwnerHandle(ctx context.Context, x library.Reach, v library.ThreadView) (string, error) {
	if !slices.ContainsFunc(v.Replies, func(r library.ReplyView) bool { return r.AuthorID == "" && r.AuthorAgent != "" }) {
		return "", nil
	}
	if x.Owned() {
		p, err := s.d.Store.GetProfile(ctx, x.Owner())
		return p.Handle, err
	}
	who, err := s.viewer(ctx, x.Caller())
	if err != nil {
		return "", err
	}
	p, err := s.person(ctx, x.Owner(), who)
	return p.Handle, err
}
