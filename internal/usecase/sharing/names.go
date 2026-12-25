package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// FindPeople is who the people field offers for q.
func (s *Service) FindPeople(ctx context.Context, owner kernel.OwnerID, q string) (PeopleFound, error) {
	return PeopleFound{People: []FoundPerson{}}, nil
}

// HostHandle is how the owner appears on one of their sources.
func (s *Service) HostHandle(ctx context.Context, owner kernel.OwnerID, hostID string) (SourceHandle, error) {
	h, err := s.host(ctx, s.d.Store, owner, hostID)
	if err != nil {
		return SourceHandle{}, err
	}
	return SourceHandle{Server: h.Name}, nil
}

// IncomingHandle is how the account of a host key appears here.
func (s *Service) IncomingHandle(ctx context.Context, k *sharingdomain.HostKey) (SourceHandle, error) {
	p, err := s.d.Store.GetProfile(ctx, k.Owner)
	return SourceHandle{Handle: p.Handle, Server: s.server()}, err
}
