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

// remove deletes the account's rows and logs it in one transaction that
// re-checks the account and the actor, then drops the file bytes nobody
// else holds (best effort: the deletion stands, and the sweeper retries
// files left behind), and forgets the account in memory. The admin log keeps
// who did it, by id only.
func (s *Service) remove(ctx context.Context, actor kernel.OwnerID, a *Account, id kernel.OwnerID, action string) error {
	if s.d.Archive == nil {
		return kernel.Unavailable("deleting accounts is not available on this server")
	}
	del := Deletion{Owner: id, Email: a.Email, Role: a.Role, Actor: actor,
		Log: Action{ID: kernel.NewID("al"), At: s.d.Clock.Now(), Actor: actor, Action: action, Target: string(id)}}
	if actor != id {
		// Admins delete members; only the owner deletes an admin.
		del.ActorRoles = []string{RoleOwner}
		if a.Role == RoleMember {
			del.ActorRoles = append(del.ActorRoles, RoleAdmin)
		}
	}
	files, err := s.d.Archive.DeleteAccount(ctx, del)
	if err != nil {
		return err
	}
	s.mu.Lock()
	// Kept as suspended: a request already past authentication, such as a
	// pairing approval, can't give the deleted account a working key
	// (review of #207).
	s.suspended[id] = true
	delete(s.quotas, id)
	s.mu.Unlock()
	if s.d.Sweeper != nil && len(files) > 0 {
		// The account is gone either way; bytes a failure leaves are no
		// one's and the storage sweep reclaims them.
		_ = s.d.Sweeper.DropUnused(context.WithoutCancel(ctx), files)
	}
	return nil
}
