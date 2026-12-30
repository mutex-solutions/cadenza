package account

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// NewAccount is what sign-in knows about a person it makes an account for.
type NewAccount struct {
	Email string
	Name  string
	Role  string // ignored for the first account, which is the owner
}

// Create makes an account (sign-in's hook). The first account is the owner;
// Local mode has only that one.
func (s *Service) Create(ctx context.Context, in NewAccount) (*Account, error) {
	release, err := s.HoldMode()
	if err != nil {
		return nil, err
	}
	defer release()
	// A password owner set up since Load is the first account, not this one.
	if err := s.adoptOwners(ctx); err != nil {
		return nil, err
	}
	var out *Account
	err = s.d.Store.InTx(ctx, func(r Repo) error {
		n, err := r.CountAccounts(ctx)
		if err != nil {
			return err
		}
		if n > 0 && !s.Public() {
			return kernel.Conflict("Local mode is one person's space").WithFix("switch the server to Public to add accounts")
		}
		out, err = s.create(ctx, r, in, n == 0)
		return err
	})
	return out, err
}

func (s *Service) create(ctx context.Context, r accountCreator, in NewAccount, first bool) (*Account, error) {
	email := ""
	if in.Email != "" {
		if email = NormalizeEmail(in.Email); email == "" {
			return nil, kernel.Invalid("%q is not an email address", in.Email)
		}
		if _, err := r.GetAccountByEmail(ctx, email); err == nil {
			return nil, kernel.Conflict("an account with %s exists", email).WithFix("sign in instead")
		} else if !kernel.Is(err, kernel.KindNotFound) {
			return nil, err
		}
	}
	// NewAccount emails are verified: invite acceptance and provider SSO prove the address.
	role := RoleMember
	if first {
		role = RoleOwner
	} else if validRole(in.Role) {
		role = in.Role
	}
	a := &Account{ID: kernel.OwnerID(kernel.NewID("o")), Email: email, Name: kernel.ClipChars(textform.Compose(kernel.ShortName(strings.TrimSpace(in.Name))), maxName), Role: role,
		CreatedAt: s.d.Clock.Now()}
	return a, r.CreateAccount(ctx, a)
}

// ByEmail finds the account with this verified address (email-link and SSO
// sign-in, shares, invites). A pending address is never returned.
func (s *Service) ByEmail(ctx context.Context, email string) (*Account, error) {
	e := NormalizeEmail(email)
	if e == "" {
		return nil, kernel.NotFound("no account with that address")
	}
	return s.d.Store.GetAccountByEmail(ctx, e)
}

// CheckSignIn refuses a sign-in to a suspended or unknown account.
func (s *Service) CheckSignIn(ctx context.Context, id kernel.OwnerID) error {
	a, err := s.get(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return kernel.Unauthorized("no such account")
	}
	if err != nil {
		return err
	}
	if a.Suspended() {
		return kernel.Forbidden("this account is suspended").WithFix("ask the server's admins")
	}
	return nil
}

// Accounts lists every account with its role and usage, never content.
func (s *Service) Accounts(ctx context.Context) (List, error) {
	all, err := s.d.Store.ListAccounts(ctx)
	if err != nil {
		return List{}, err
	}
	usage, err := s.d.Store.AllUsage(ctx)
	if err != nil {
		return List{}, err
	}
	seen, err := s.d.Store.LastActive(ctx)
	if err != nil {
		return List{}, err
	}
	handles, err := s.d.Store.Handles(ctx)
	if err != nil {
		return List{}, err
	}
	out := List{Accounts: make([]View, 0, len(all))}
	for _, a := range all {
		u := usage[a.ID]
		q := s.Limits(a.ID)
		u.MaxArtifacts, u.MaxBytes = q.MaxArtifacts, q.MaxBytes
		status := StatusActive
		if a.Suspended() {
			status = StatusDisabled
		}
		var last int64
		if at, ok := seen[a.ID]; ok {
			last = kernel.Millis(at)
		}
		out.Accounts = append(out.Accounts, View{ID: string(a.ID), Email: a.Email, Name: a.Name, Role: a.Role, Handle: handles[a.ID],
			Suspended: a.Suspended(), Status: status, CreatedAt: kernel.Millis(a.CreatedAt), LastActiveAt: last, Usage: u})
	}
	return out, nil
}

// AdminEmails are the verified addresses of the owner and the admins who are
// not suspended: who hears about reports.
func (s *Service) AdminEmails(ctx context.Context) ([]string, error) {
	all, err := s.d.Store.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, a := range all {
		if a.Admin() && !a.Suspended() && a.Email != "" {
			out = append(out, a.Email)
		}
	}
	return out, nil
}

// SetRole makes another account an admin or a member. The owner's role never
// changes, and nobody changes their own. The open reports of an admin who
// becomes a member go back to the other admins.
func (s *Service) SetRole(ctx context.Context, actor kernel.OwnerID, id kernel.OwnerID, role string) error {
	if !validRole(role) {
		return kernel.Invalid("the role is admin or member, not %q", role)
	}
	return s.d.Store.InTx(ctx, func(r Repo) error {
		if _, _, err := mayChange(ctx, r, actor, id); err != nil {
			return err
		}
		if ok, err := r.SetRole(ctx, id, role); err != nil || !ok {
			return orOwner(err, ok)
		}
		if role == RoleMember {
			if err := r.ReleaseAccountReports(ctx, id); err != nil {
				return err
			}
		}
		return s.log(ctx, r, actor, "role", string(id), role)
	})
}

// changeOther runs change on another account than actor's, after checking
// actor may change it: admins change members, only the owner changes admins.
func (s *Service) changeOther(ctx context.Context, actor, id kernel.OwnerID, change func(r Repo, actor, target *Account) error) error {
	return s.d.Store.InTx(ctx, func(r Repo) error {
		me, target, err := mayChange(ctx, r, actor, id)
		if err != nil {
			return err
		}
		return change(r, me, target)
	})
}

// mayChange locks and reads both accounts and refuses a change the rules of
// changeOther don't allow. A role changes, and an account is suspended or
// deleted, under the same locks, so what is read here holds until the change
// is stored. Nothing may be locked before.
func mayChange(ctx context.Context, r Repo, actor, id kernel.OwnerID) (me, target *Account, err error) {
	if actor == id {
		return nil, nil, kernel.Forbidden("you can't change your own account here")
	}
	if err := r.LockOwners(ctx, actor, id); err != nil {
		return nil, nil, err
	}
	if me, target, err = r.GetTwoAccounts(ctx, actor, id); err != nil {
		return nil, nil, err
	}
	switch {
	case !me.Admin() || me.Suspended(): // maybe only since the request came in
		return nil, nil, kernel.Forbidden("only an admin changes another account")
	case target.Role == RoleOwner:
		return nil, nil, kernel.Forbidden("the owner's account can't be changed")
	case target.Role == RoleAdmin && me.Role != RoleOwner:
		return nil, nil, kernel.Forbidden("only the owner changes an admin's account")
	}
	return me, target, nil
}

// actingAdmin is the account behind a change to the whole server, read again
// in the change's transaction: the request may have come in while it was still
// an admin.
func actingAdmin(ctx context.Context, r Repo, actor kernel.OwnerID) (*Account, error) {
	me, err := r.GetAccount(ctx, actor)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	if err != nil || !me.Admin() || me.Suspended() {
		return nil, kernel.Forbidden("only an admin of this server can do this")
	}
	return me, nil
}

// holdAdmin is actingAdmin for a change that may wait for nothing it holds: the
// account stays an admin until the change is stored. The owner's account is
// never suspended, deleted or given another role, so only another admin's is
// locked and read again.
func holdAdmin(ctx context.Context, r Repo, actor kernel.OwnerID) (*Account, error) {
	me, err := actingAdmin(ctx, r, actor)
	if err != nil || me.Role == RoleOwner {
		return me, err
	}
	if err := r.LockOwner(ctx, actor); err != nil {
		return nil, err
	}
	return actingAdmin(ctx, r, actor)
}

// CheckAdmin refuses an account that is not an admin who can act now. The HTTP
// API asks right before it answers an admin's read, and other contexts before
// a change.
func (s *Service) CheckAdmin(ctx context.Context, id kernel.OwnerID) error {
	_, err := actingAdmin(ctx, s.d.Store, id)
	return err
}

func orOwner(err error, ok bool) error {
	if err != nil || ok {
		return err
	}
	return kernel.Forbidden("the owner's account can't be changed")
}
