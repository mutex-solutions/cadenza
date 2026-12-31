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

// methodInvite is how a session began that an invite link's join opened.
const methodInvite = "invite"

// CheckInviteLink tells the join page only whether the link can still be used,
// or that c's browser is signed in to the account it made with it.
func (s *Signin) CheckInviteLink(ctx context.Context, c Client, token string) (joined bool, err error) {
	if g, err := s.joinedHere(ctx, s.d.Store, c, kernel.HashSecret(token)); err != nil || g != nil {
		return g != nil, err
	}
	if _, err := s.inviteLinkSettings(ctx, s.d.Store); err != nil {
		return false, err
	}
	return false, s.d.Invites.CheckInviteLink(ctx, token)
}

// joinedHere finds the session that c's browser got by joining with this very
// link: the one it sent, or one that another of its tabs was given just now
// (joinPress). nil when there is none.
func (s *Signin) joinedHere(ctx context.Context, r Repo, c Client, link string) (*Grant, error) {
	for _, token := range []string{c.OldToken, c.token} {
		if token == "" {
			continue
		}
		d, err := r.GetSigninDeviceByToken(ctx, kernel.HashSecret(token))
		if kernel.Is(err, kernel.KindNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if d.Method != methodInvite || !d.SignedIn(s.d.Clock.Now()) {
			continue
		}
		if joined, err := r.JoinedByLink(ctx, link, d.Account); err != nil {
			return nil, err
		} else if joined {
			return &Grant{Token: token, Device: d, knownBrowser: true}, nil
		}
	}
	return nil, nil
}

// joinPress makes all presses of one browser on one link lead to the same
// session, as a repeated press of Sign in does (presses).
func (s *Signin) joinPress(c Client, link string) Client {
	c.Press = c.Binding
	c.token = s.presses.token(c, "", link)
	return c
}

// LinkSignup is what a member confirms in the browser.
type LinkSignup struct {
	Token, Name, Terms string
	NoPasskey          bool
}

// JoinByLink spends one place, creates the member and opens the browser
// in a single transaction. A failed sign-in never strands a new member. A
// browser that joined with the link in another tab gets that session again,
// without recovery codes: that tab shows them.
func (s *Signin) JoinByLink(ctx context.Context, c Client, in LinkSignup) (Grant, []string, error) {
	link := kernel.HashSecret(in.Token)
	c = s.joinPress(c, link)
	if g, err := s.joinedHere(ctx, s.d.Store, c, link); err != nil {
		return Grant{}, nil, err
	} else if g != nil {
		return *g, nil, nil
	}
	g, codes, err := s.joinNew(ctx, c, in, link)
	if err != nil {
		// The other tab may have been first since.
		if first, readErr := s.joinedHere(ctx, s.d.Store, c, link); readErr == nil && first != nil {
			return *first, nil, nil
		}
	}
	return g, codes, err
}

func (s *Signin) joinNew(ctx context.Context, c Client, in LinkSignup, link string) (Grant, []string, error) {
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
	g, err := s.openWith(ctx, c, methodInvite, func(r Repo) (*Account, error) {
		st, err := s.inviteLinkSettings(ctx, r)
		if err != nil {
			return nil, err
		}
		id, err := s.d.Invites.JoinByLink(ctx, r, in.Token, in.Name)
		if err != nil {
			return nil, err
		}
		// Joins with one link take turns from here on, so another tab's is seen.
		if first, err := s.joinedHere(ctx, r, c, link); err != nil {
			return nil, err
		} else if first != nil {
			return nil, kernel.Conflict("this browser joined with this invite link already")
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
