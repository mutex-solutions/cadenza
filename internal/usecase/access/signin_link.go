package access

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// A link can bootstrap a passkey even with email off. It must not admit
// people on a company-only server, even if the policy changed after issue.
func (s *Signin) inviteLinkSettings(ctx context.Context, r Repo) (Settings, error) {
	if s.d.Invites == nil || s.localMode() {
		return Settings{}, kernel.Conflict("invite links need a Public server")
	}
	st, err := s.settings(ctx, r)
	if err != nil {
		return Settings{}, err
	}
	if !st.Allows(MethodRecovery, AccountMember) {
		return Settings{}, kernel.Forbidden("this server requires company sign-in")
	}
	return st, nil
}

// NewInviteLink uses the web address, which can differ from the API address.
func (s *Signin) NewInviteLink(ctx context.Context, actor kernel.OwnerID, in account.InviteLinkInput) (account.InviteLinkOutput, error) {
	if _, err := s.inviteLinkSettings(ctx, s.d.Store); err != nil {
		return account.InviteLinkOutput{}, err
	}
	return s.d.Invites.NewInviteLink(ctx, actor, s.d.WebURL, in)
}

// CheckInviteLink tells the join page only whether the link can still be used.
func (s *Signin) CheckInviteLink(ctx context.Context, token string) error {
	if _, err := s.inviteLinkSettings(ctx, s.d.Store); err != nil {
		return err
	}
	return s.d.Invites.CheckInviteLink(ctx, token)
}

// LinkSignup is what a member confirms in the browser.
type LinkSignup struct {
	Token, Name, Terms string
	NoPasskey          bool
}

// JoinByLink spends one place, creates the member and opens the browser
// in a single transaction. A failed sign-in never strands a new member.
func (s *Signin) JoinByLink(ctx context.Context, c Client, in LinkSignup) (Grant, []string, error) {
	if s.d.Invites == nil {
		return Grant{}, nil, kernel.Conflict("invite links need a Public server")
	}
	release, err := s.d.Invites.HoldMode()
	if err != nil {
		return Grant{}, nil, err
	}
	defer release()
	if _, err := s.inviteLinkSettings(ctx, s.d.Store); err != nil {
		return Grant{}, nil, err
	}
	if err := s.d.Invites.CheckJoin(ctx, in.Token, in.Name); err != nil {
		return Grant{}, nil, err
	}
	var codes []string
	var offerPasskey bool
	g, err := s.openWith(ctx, c, "invite", func(r Repo) (*Account, error) {
		st, err := s.inviteLinkSettings(ctx, r)
		if err != nil {
			return nil, err
		}
		id, err := s.d.Invites.JoinByLink(ctx, r, in.Token, in.Name)
		if err != nil {
			return nil, err
		}
		if in.Terms != "" {
			if err := r.AcceptTerms(ctx, string(id), in.Terms, s.d.Clock.Now()); err != nil {
				return nil, err
			}
		}
		// A member without email may postpone or cancel passkey setup.
		offerPasskey = !in.NoPasskey && s.d.Passkeys != nil && st.Passkey
		codes, err = s.replaceCodes(ctx, r, id)
		if err != nil {
			return nil, err
		}
		return r.Account(ctx, id)
	})
	if err != nil {
		return Grant{}, nil, err
	}
	s.d.Invites.LinkJoined()
	g.NeedsPasskey = offerPasskey
	return g, codes, nil
}
