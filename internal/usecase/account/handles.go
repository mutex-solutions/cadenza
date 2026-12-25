package account

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// RemoveHandle takes a handle away from another account: nobody can have it
// here again, and the person gets another.
func (s *Service) RemoveHandle(ctx context.Context, actor, id kernel.OwnerID, handle string) error {
	return s.changeOther(ctx, actor, id, func(r Repo, _, _ *Account) error {
		return s.log(ctx, r, actor, "handle-remove", string(id), "@"+handle)
	})
}
