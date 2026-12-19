package links

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/linksdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Service answers what a pasted link points at (links/resolve).
type Service struct {
	hosts     map[string]bool
	artifacts Artifacts
	copies    Copies
}

// NewService returns the link service for a server reached at hosts (each
// host[:port], e.g. from CADENZA_PUBLIC_URL).
func NewService(hosts []string, artifacts Artifacts, copies Copies) *Service {
	m := map[string]bool{}
	for _, h := range hosts {
		m[strings.ToLower(h)] = true
	}
	return &Service{hosts: m, artifacts: artifacts, copies: copies}
}

// Resolve says what raw points at for viewer, who is empty when signed out.
// A signed-out caller learns nothing about private links, not even whether
// they exist (R46); a signed-in one gets not found for anything missing or
// not theirs.
func (s *Service) Resolve(ctx context.Context, viewer kernel.OwnerID, raw string) (LinkResolution, error) {
	l, err := Parse(raw)
	if err != nil {
		return LinkResolution{}, err
	}
	out := LinkResolution{Kind: l.Kind, Host: l.Host, ID: l.ID, URL: l.String()}
	if !s.hosts[l.Host] {
		out.State = linksdomain.LinkOtherHost
		return out, nil
	}
	if l.Kind == linksdomain.LinkPublic {
		return found(out, linksdomain.LinkReadOnly)(s.copies.PublicCopy(ctx, l.ID))
	}
	if viewer == "" {
		out.State = linksdomain.LinkSignIn
		return out, nil
	}
	if l.Kind == linksdomain.LinkShared {
		return found(out, linksdomain.LinkOpen)(s.copies.SharedCopy(ctx, l.ID, viewer))
	}
	title, err := s.artifacts.ArtifactTitle(ctx, viewer, l.ID)
	return found(out, linksdomain.LinkOpen)(Copy{Title: title}, err)
}

// found fills in the answer from a lookup: the title and state when it was
// found, not found when it wasn't, and any other error as it is.
func found(out LinkResolution, state string) func(Copy, error) (LinkResolution, error) {
	return func(c Copy, err error) (LinkResolution, error) {
		switch {
		case kernel.Is(err, kernel.KindNotFound):
			out.State = linksdomain.LinkNotFound
			return out, nil
		case err != nil:
			return LinkResolution{}, err
		}
		if c.PendingShare != "" {
			out.State, out.ShareID = linksdomain.LinkPending, c.PendingShare
			return out, nil
		}
		out.State, out.Title = state, c.Title
		return out, nil
	}
}
