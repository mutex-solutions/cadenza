package account

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// maxLinkPeople bounds one link where no daily limit does, so that adding up
// places never overflows.
const maxLinkPeople = 1_000_000

// check fills in one person and 7 days, and refuses what a link can't be for.
func (in *InviteLinkInput) check() error {
	if in.People == 0 {
		in.People = 1
	}
	if in.Days == 0 {
		in.Days = 7
	}
	if in.People < 1 || !slices.Contains([]int{1, 7, 30}, in.Days) {
		return kernel.Invalid("choose at least one person and 1, 7 or 30 days")
	}
	if in.People > maxLinkPeople {
		return kernel.Invalid("one link is for at most %d people", maxLinkPeople)
	}
	return nil
}

// NewInviteLink reserves places under the same lock and daily limit as email invites.
func (s *Service) NewInviteLink(ctx context.Context, actor kernel.OwnerID, web string, in InviteLinkInput) (InviteLinkOutput, error) {
	if !s.Public() {
		return InviteLinkOutput{}, kernel.Conflict("Local mode has no other accounts")
	}
	if err := in.check(); err != nil {
		return InviteLinkOutput{}, err
	}
	token := kernel.NewSecret("cz_join_")
	now := s.d.Clock.Now()
	link := InviteLink{ID: kernel.NewID("il"), InvitedBy: string(actor), People: int64(in.People), ExpiresAt: kernel.Millis(now.Add(time.Duration(in.Days) * 24 * time.Hour))}
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		if err := r.LockOwner(ctx, actor); err != nil {
			return err
		}
		by, err := r.GetAccount(ctx, actor)
		if err != nil {
			return err
		}
		if !by.Admin() || by.Suspended() {
			return kernel.Forbidden("only admins can make invite links")
		}
		n, err := r.CountInvitesSince(ctx, actor, now.Add(-24*time.Hour))
		if err != nil {
			return err
		}
		if limit := s.Limits(actor).InvitesPerDay; limit > 0 && link.People > int64(limit)-n {
			return kernel.Forbidden("this link would exceed your limit of %d invites a day", limit).WithFix("invite fewer people or try again tomorrow")
		}
		if err := r.CreateInviteLink(ctx, link, kernel.HashSecret(token), now); err != nil {
			return err
		}
		return s.log(ctx, r, actor, "invite-link", link.ID, RoleMember)
	})
	if err != nil {
		return InviteLinkOutput{}, err
	}
	return InviteLinkOutput{ID: link.ID, Link: strings.TrimRight(web, "/") + "/signin/email#token=" + token}, nil
}

// Resolve current labels rather than keeping a copy of a deleted member’s name.
// works says whose links work now.
func (s *Service) inviteLinks(ctx context.Context, names map[kernel.OwnerID]string, works map[kernel.OwnerID]bool) ([]InviteLink, error) {
	if !s.Public() {
		return []InviteLink{}, nil
	}
	links, err := s.d.Store.InviteLinks(ctx)
	if err != nil {
		return nil, err
	}
	now := kernel.Millis(s.d.Clock.Now())
	for i := range links {
		l := &links[i]
		by := kernel.OwnerID(l.InvitedBy)
		l.InvitedBy = names[by]
		l.Ended = l.Ended || l.Used >= l.People || l.ExpiresAt <= now || !works[by]
		for j, id := range l.Joined {
			l.Joined[j] = names[kernel.OwnerID(id)]
		}
	}
	return links, nil
}

// EndInviteLink keeps the history but closes all remaining places.
func (s *Service) EndInviteLink(ctx context.Context, actor kernel.OwnerID, id string) error {
	if !s.Public() {
		return kernel.Conflict("Local mode has no other accounts")
	}
	return s.d.Store.InTx(ctx, func(r Repo) error {
		if _, err := holdAdmin(ctx, r, actor); err != nil {
			return err
		}
		if err := r.EndInviteLink(ctx, id); err != nil {
			return err
		}
		return s.log(ctx, r, actor, "invite-link-end", id, "")
	})
}

type accountCreator interface {
	CreateAccount(ctx context.Context, a *Account) error
	GetAccountByEmail(ctx context.Context, email string) (*Account, error)
}

// JoinRepo is the part of a sign-in transaction needed to claim a place.
type JoinRepo interface {
	accountCreator
	UseInviteLink(ctx context.Context, hash string, member kernel.OwnerID, now time.Time) error
	// JoinedByLink reports whether member's account was made with the link.
	JoinedByLink(ctx context.Context, hash string, member kernel.OwnerID) (bool, error)
}

// CheckInviteLink reads the same availability that claiming a place checks again.
func (s *Service) CheckInviteLink(ctx context.Context, token string) error {
	if !s.Public() {
		return kernel.Conflict("Local mode has no other accounts")
	}
	return s.d.Store.CheckInviteLink(ctx, kernel.HashSecret(token), s.d.Clock.Now())
}

// CheckJoin refuses what JoinByLink would refuse now. It only reads, so a
// link that is no use never waits for the database's writer.
func (s *Service) CheckJoin(ctx context.Context, token, name string) error {
	err := s.CheckInviteLink(ctx, token)
	if kernel.Is(err, kernel.KindConflict) {
		return err
	}
	// Keep the same answer for a blank name even when the link has ended.
	if !kernel.HasName(kernel.ShortName(name)) {
		return errNoName()
	}
	return err
}

func joinName(name string) string { return kernel.CleanName(kernel.ShortName(name)) }

func errNoName() error { return kernel.Invalid("enter your name") }

// JoinByLink creates only a fresh member, never a verified address. A refused
// claim rolls back the account along with the rest of the sign-in.
func (s *Service) JoinByLink(ctx context.Context, r JoinRepo, token, name string) (kernel.OwnerID, error) {
	if !s.Public() {
		return "", kernel.Conflict("Local mode has no other accounts")
	}
	name = joinName(name)
	if name == "" {
		return "", errNoName()
	}
	a, err := s.create(ctx, r, NewAccount{Name: name, Role: RoleMember}, false)
	if err != nil {
		return "", err
	}
	return a.ID, r.UseInviteLink(ctx, kernel.HashSecret(token), a.ID, s.d.Clock.Now())
}

// LinkJoined counts a committed sign-in with the other invitation metrics.
func (s *Service) LinkJoined() { s.invited.Add(1) }
