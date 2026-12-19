package account

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// DeleteSelf deletes the caller's own account and everything it keeps,
// once confirm is its email address (or its id when it has none). The owner
// can't: a server always has its owner. The caller checks the sign-in is
// fresh first.
func (s *Service) DeleteSelf(ctx context.Context, id kernel.OwnerID, confirm string) error {
	a, err := s.get(ctx, id)
	if err != nil {
		return err
	}
	if a.Role == RoleOwner {
		return kernel.Forbidden("the owner's account can't be deleted").
			WithFix("a server always has its owner; to stop using it, export your data and shut the server down")
	}
	if err := confirmed(a, confirm); err != nil {
		return err
	}
	return s.remove(ctx, id, a, id, "delete-self")
}

// DeleteMember deletes another account and everything it keeps, as an
// admin: admins delete members, only the owner deletes admins, and nobody
// deletes the owner or themselves here.
func (s *Service) DeleteMember(ctx context.Context, actor, id kernel.OwnerID, confirm string) error {
	var target *Account
	err := s.changeOther(ctx, actor, id, func(_ Repo, _ *Account, t *Account) error {
		target = t
		return nil
	})
	if err != nil {
		return err
	}
	if err := confirmed(target, confirm); err != nil {
		return err
	}
	return s.remove(ctx, actor, target, id, "delete")
}

// confirmed checks the typed confirmation: the account's email, or its id
// when it has none.
func confirmed(a *Account, confirm string) error {
	want := a.Email
	if want == "" {
		want = string(a.ID)
	}
	if !strings.EqualFold(strings.TrimSpace(confirm), want) {
		return kernel.Invalid("the confirmation doesn't match").WithFix("type %s exactly to delete the account", want)
	}
	return nil
}

// remove deletes the account's rows, then the file bytes nobody else holds,
// and forgets it in memory; the admin log keeps who did it, by id only.
func (s *Service) remove(ctx context.Context, actor kernel.OwnerID, a *Account, id kernel.OwnerID, action string) error {
	if s.d.Archive == nil {
		return kernel.Unavailable("deleting accounts is not available on this server")
	}
	files, err := s.d.Archive.DeleteAccount(ctx, id, a.Email)
	if err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.suspended, id)
	delete(s.quotas, id)
	s.mu.Unlock()
	if s.d.Sweeper != nil && len(files) > 0 {
		if err := s.d.Sweeper.DropUnused(ctx, files); err != nil {
			return err
		}
	}
	return s.d.Store.InTx(ctx, func(r Repo) error { return s.log(ctx, r, actor, action, string(id), "") })
}
