package account

import (
	"cmp"
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/onesite"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// PrefixInvite starts an invite token; only its hash is stored.
const PrefixInvite = "cz_inv_"

// InvitePath is the web page an invite link opens: InvitePath + token.
const InvitePath = "/invite/"

// UseInviteSignIn connects the sign-in policy before serving requests.
func (s *Service) UseInviteSignIn(check func(context.Context) (bool, error)) {
	s.canAcceptInvites = check
}

// Invite invites someone to make an account (Public mode only). Each inviter
// may send InvitesPerDay a day, and an address that asked for no invites
// gets none. The link is in the answer once, in case delivery fails.
func (s *Service) Invite(ctx context.Context, actor kernel.OwnerID, in InviteInput) (InviteOutput, error) {
	if !s.Public() {
		return InviteOutput{}, kernel.Conflict("Local mode has no other accounts").
			WithFix("switch the server to Public in Settings → Server admin → Server")
	}
	if err := kernel.CheckMailAddress(in.Email); err != nil {
		return InviteOutput{}, err
	}
	email := NormalizeEmail(in.Email)
	if email == "" {
		return InviteOutput{}, kernel.Invalid("%q is not an email address", in.Email)
	}
	role := in.Role
	if role == "" {
		role = RoleMember
	}
	if !validRole(role) {
		return InviteOutput{}, kernel.Invalid("the role is admin or member, not %q", in.Role)
	}
	// The inviter may be a password owner set up since Load.
	inviter, err := s.get(ctx, actor)
	if err != nil {
		return InviteOutput{}, err
	}
	// Only the owner makes admins, by invite as by role change (changeOther).
	if role == RoleAdmin && inviter.Role != RoleOwner {
		return InviteOutput{}, kernel.Forbidden("only the owner can invite an admin").WithFix("invite them as a member")
	}
	if err := s.requireInviteSignIn(ctx); err != nil {
		return InviteOutput{}, err
	}
	profile, err := s.d.Store.GetProfile(ctx, actor)
	if err != nil {
		return InviteOutput{}, err
	}
	token := kernel.NewSecret(PrefixInvite)
	now := s.d.Clock.Now()
	inv := &Invite{ID: kernel.NewID("iv"), TokenHash: kernel.HashSecret(token), Email: email, Role: role, InvitedBy: actor,
		CreatedAt: now, ExpiresAt: now.Add(InviteTTL)}
	var by *Account
	err = s.d.Store.InTx(ctx, func(r Repo) error {
		if err := r.LockOwner(ctx, actor); err != nil {
			return err
		}
		var err error
		if by, err = s.checkInvite(ctx, r, actor, email, now); err != nil {
			return err
		}
		if err := r.CreateInvite(ctx, inv); err != nil {
			return err
		}
		return s.log(ctx, r, actor, "invite", email, role)
	})
	if err != nil {
		return InviteOutput{}, err
	}
	link := strings.TrimRight(s.d.Config.PublicURL, "/") + InvitePath + token
	out := InviteOutput{InviteView: inviteOut(inv, by.Label()), Link: link}
	out.Emailed = s.mail(ctx, "an invite email", inviteMail(email, inviterName(profile, by), link))
	return out, nil
}

func (s *Service) requireInviteSignIn(ctx context.Context) error {
	if s.canAcceptInvites != nil && s.d.Mailer != nil && s.d.Mailer.Enabled() {
		ready, err := s.canAcceptInvites(ctx)
		if err != nil || ready {
			return err
		}
	}
	return kernel.Conflict("email invites require email sign-in").
		WithFix("set up email and turn on Email code, then invite again")
}

// checkInvite returns the inviter, who must be an admin still. Only a verified
// email counts as having an account; a pending address never blocks an invite.
func (s *Service) checkInvite(ctx context.Context, r Repo, actor kernel.OwnerID, email string, now time.Time) (*Account, error) {
	by, err := actingAdmin(ctx, r, actor)
	if err != nil {
		return nil, err
	}
	n, err := r.CountInvitesSince(ctx, actor, now.Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	if limit := s.Limits(actor).InvitesPerDay; limit > 0 && n >= int64(limit) {
		return nil, kernel.Forbidden("you sent %d invites today, the most for one day", n).WithFix("try again tomorrow")
	}
	if stopped, err := r.InviteStopped(ctx, email); err != nil || stopped {
		if err == nil {
			err = kernel.Forbidden("%s asked not to get invites", email)
		}
		return nil, err
	}
	if _, err := r.GetAccountByEmail(ctx, email); err == nil {
		return nil, kernel.Conflict("%s already has an account", email)
	} else if !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	open, err := r.OpenInvites(ctx, now)
	if err != nil {
		return nil, err
	}
	for i := range open {
		if open[i].Email == email {
			return nil, kernel.Conflict("%s is already invited", email).WithFix("resend that invite, or revoke it and invite again")
		}
	}
	return by, nil
}

// mail sends m if email is set up; false if it is off or failed (the
// caller's change stands, and an invite's link can be copied instead). The log says which
// email it was, what, and why it failed, for the operator.
func (s *Service) mail(ctx context.Context, what string, m Mail) bool {
	if s.d.Mailer == nil || !s.d.Mailer.Enabled() {
		return false
	}
	if err := s.d.Mailer.Send(ctx, m); err != nil {
		s.d.Log.WarnContext(ctx, "sending "+what+" failed", "error", err)
		return false
	}
	return true
}

// inviterName is who an invite says it is from. A handle and a name count only
// if they can't become a link in the email (onesite.ReadsAsAddress,
// sharingdomain.MailName); the verified address stands in for them.
func inviterName(profile sharingdomain.Profile, by *Account) string {
	name, handle := profile.MailName(), profile.Handle
	if onesite.ReadsAsAddress(handle) {
		handle = ""
	}
	switch {
	case handle != "" && name != "":
		return name + " (@" + handle + ")"
	case handle != "":
		return "@" + handle
	case name != "":
		return name
	case sharingdomain.MailName(by.Name) == "" && by.Name != "":
		return cmp.Or(by.Email, "An admin")
	default:
		return by.Label()
	}
}

// inviteMail goes only to an address without an account (checkInvite). So it
// doesn't say that Settings can allow invites again: that takes an account.
func inviteMail(to, by, link string) Mail {
	subject := by + " invited you to Cadenza"
	if u, err := url.Parse(link); err == nil && u.Host != "" {
		subject += " on " + u.Host
	}
	return Mail{To: to, Subject: subject,
		Text: subject + ". Read what your agents make and answer when they ask.\n\n" +
			"Make your account: " + link + "\n\nThe link works for 14 days.\n\n" +
			"Not interested? Open the link and choose \"Stop all invites to this address\", and nobody on this server can invite you.\n"}
}

func inviteOut(i *Invite, by string) InviteView {
	return InviteView{ID: i.ID, Email: i.Email, Role: i.Role, InvitedBy: by, CreatedAt: kernel.Millis(i.CreatedAt),
		ExpiresAt: kernel.Millis(i.ExpiresAt)}
}

// Invites lists member links and pending email invites. An invite to an
// address that has joined another way (open sign-up, SSO) is not waiting
// for anyone, so it is left out. One whose sender is suspended or no admin
// reads as ended until they are one again.
func (s *Service) Invites(ctx context.Context) (InviteList, error) {
	list, err := s.d.Store.OpenInvites(ctx, s.d.Clock.Now())
	if err != nil {
		return InviteList{}, err
	}
	all, err := s.d.Store.ListAccounts(ctx)
	if err != nil {
		return InviteList{}, err
	}
	names := make(map[kernel.OwnerID]string, len(all))
	works := make(map[kernel.OwnerID]bool, len(all))
	joined := make(map[string]bool, len(all))
	for i := range all {
		names[all[i].ID], works[all[i].ID] = all[i].Label(), all[i].invites()
		if all[i].Email != "" {
			joined[NormalizeEmail(all[i].Email)] = true
		}
	}
	links, err := s.inviteLinks(ctx, names, works)
	if err != nil {
		return InviteList{}, err
	}
	out := InviteList{Links: links, Invites: make([]InviteView, 0, len(list))}
	for i := range list {
		if joined[NormalizeEmail(list[i].Email)] {
			continue
		}
		v := inviteOut(&list[i], names[list[i].InvitedBy])
		v.Ended = !works[list[i].InvitedBy]
		out.Invites = append(out.Invites, v)
	}
	return out, nil
}

// RevokeInvite cancels an invite; its link stops working.
func (s *Service) RevokeInvite(ctx context.Context, actor kernel.OwnerID, id string) error {
	return s.d.Store.InTx(ctx, func(r Repo) error {
		// An admin's invite is the owner's to cancel, as an admin's account is.
		me, err := holdAdmin(ctx, r, actor)
		if err != nil {
			return err
		}
		if me.Role != RoleOwner {
			open, err := r.OpenInvites(ctx, s.d.Clock.Now())
			if err != nil {
				return err
			}
			for _, inv := range open {
				if inv.ID == id && inv.Role == RoleAdmin {
					return kernel.Forbidden("only the owner can cancel an admin's invite")
				}
			}
		}
		ok, err := r.CloseInvite(ctx, id, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("no open invite %s", id)
		}
		return s.log(ctx, r, actor, "invite-revoke", id, "")
	})
}

func (s *Service) usableInvite(ctx context.Context, r inviteReader, token string) (*Invite, error) {
	return s.usableInviteOf(ctx, r, kernel.HashSecret(strings.TrimSpace(token)))
}

// usableInviteOf is usableInvite by the stored hash of the token.
func (s *Service) usableInviteOf(ctx context.Context, r inviteReader, hash string) (*Invite, error) {
	inv, err := r.GetInviteByToken(ctx, hash)
	if err == nil && inv.AcceptedBy != "" {
		return nil, InviteUsed("this invite link is not valid any more")
	}
	if kernel.Is(err, kernel.KindNotFound) || (err == nil && !inv.Usable(s.d.Clock.Now())) {
		return nil, errInviteOver()
	}
	return inv, err
}

// InviteUsed refuses an invitation to the server that somebody joined with:
// most who open it again are that person.
func InviteUsed(msg string) error {
	return kernel.NotFound("%s", msg).WithFix("if you already joined, sign in").WithReason(kernel.ReasonUsed)
}

func errInviteOver() error {
	return kernel.NotFound("this invite link is not valid any more").WithFix("ask whoever invited you for a new one")
}

// CheckInvite is what an invite link is for, for the sign-up page.
func (s *Service) CheckInvite(ctx context.Context, token string) (InviteInfo, error) {
	inv, err := s.usableInvite(ctx, s.d.Store, token)
	if err != nil {
		return InviteInfo{}, err
	}
	by, err := s.d.Store.GetAccount(ctx, inv.InvitedBy)
	if err != nil {
		return InviteInfo{}, err
	}
	return InviteInfo{Email: inv.Email, Role: inv.Role, InvitedBy: inviterName(sharingdomain.Profile{}, by), ExpiresAt: kernel.Millis(inv.ExpiresAt)}, nil
}

// InviteEmail is the address an open invite is for. Sign-in uses it to email
// the invited person a link that finishes making their account.
func (s *Service) InviteEmail(ctx context.Context, token string) (string, error) {
	if !s.Public() {
		return "", kernel.Conflict("this server is in Local mode, which has no other accounts")
	}
	inv, err := s.usableInvite(ctx, s.d.Store, token)
	if err != nil {
		return "", err
	}
	return inv.Email, nil
}

// StopInvites is the "stop all invites to this address" link: every invite
// to that address closes, those to artifacts and copies too, also where they
// wait for an account that has it, and nobody can invite it until its account
// allows that (AllowInvites). It works on expired invites too.
func (s *Service) StopInvites(ctx context.Context, token string) error {
	inv, err := s.d.Store.GetInviteByToken(ctx, kernel.HashSecret(strings.TrimSpace(token)))
	if kernel.Is(err, kernel.KindNotFound) {
		return kernel.NotFound("this invite link is not valid")
	}
	if err != nil {
		return err
	}
	return s.stopInvites(ctx, inv.Email)
}

// InvitesStopped reports whether email asked for no more invites; share
// invites (the sharing context) honour the same list.
func (s *Service) InvitesStopped(ctx context.Context, email string) (bool, error) {
	email = stopAddress(email)
	if email == "" {
		return false, nil
	}
	return s.d.Store.InviteStopped(ctx, email)
}

// stopAddress is an address as the list of stopped invites keeps it. Sharing
// mails to addresses no account can have as well, so it doesn't check.
func stopAddress(address string) string { return strings.ToLower(strings.TrimSpace(address)) }

// StopInvitesTo is StopInvites for an address another context's invite was
// sent to (a share invite's "stop all invites" link).
func (s *Service) StopInvitesTo(ctx context.Context, email string) error {
	return s.stopInvites(ctx, email)
}

// StoppedInvites is the stop of the address the signed-in person confirmed, for
// their own Settings. confirmed is what this request read of their account.
func (s *Service) StoppedInvites(ctx context.Context, confirmed string) (StoppedInvites, error) {
	if NormalizeEmail(confirmed) == "" {
		return StoppedInvites{}, nil
	}
	stopped, err := s.InvitesStopped(ctx, confirmed)
	if err != nil || !stopped {
		return StoppedInvites{}, err
	}
	return StoppedInvites{Email: confirmed}, nil
}

// AllowInvites lifts the stop of address for the account that has it confirmed
// at that moment: what is sent from then on arrives, what the stop ended stays
// ended. The stop link in an email stops them again.
func (s *Service) AllowInvites(ctx context.Context, id kernel.OwnerID, address string) error {
	email := NormalizeEmail(address)
	return s.d.Store.InTx(ctx, func(r Repo) error {
		if err := r.LockOwner(ctx, id); err != nil {
			return err
		}
		a, err := r.GetAccount(ctx, id)
		if err != nil {
			return err
		}
		if email == "" || NormalizeEmail(a.Email) != email {
			return kernel.Conflict("this isn't your account's email").WithFix("open Settings → Account again")
		}
		if err := lockInviteStop(ctx, r, email); err != nil {
			return err
		}
		return r.RemoveInviteStop(ctx, email)
	})
}

// lockInviteStop makes stopping and allowing invites to an address wait for
// each other: a stop has ended all it ends before invites are allowed again.
// The address may have no account, so it is locked itself, after an account.
func lockInviteStop(ctx context.Context, r Repo, email string) error {
	return r.LockOwner(ctx, kernel.OwnerID("invite-stop:"+email))
}

func (s *Service) stopInvites(ctx context.Context, address string) error {
	email, now := stopAddress(address), s.d.Clock.Now()
	if email == "" {
		return kernel.Invalid("this invite has no address to stop invites to")
	}
	batch := s.d.Bus.Batch()
	return eventlog.InTx(ctx, batch, s.d.Store.InTx, func(r Repo) error {
		if err := lockInviteStop(ctx, r, email); err != nil {
			return err
		}
		if err := r.AddInviteStop(ctx, email, now); err != nil {
			return err
		}
		if err := r.CloseInvitesTo(ctx, email, now); err != nil {
			return err
		}
		ended, err := r.EndMailedShares(ctx, email, now)
		if err != nil {
			return err
		}
		for _, e := range ended {
			if _, err := batch.Append(ctx, r, eventlogdomain.Event{Owner: e.Person, Kind: eventlogdomain.EventSharedChanged, RefID: e.ID, At: now}); err != nil {
				return err
			}
		}
		return r.CancelShareInvites(ctx, email, now)
	})
}

// SignUp makes a member account for an address an emailed code just proved;
// sign-in checks the server is open to sign-up. When the address already has
// an account (an invite, or a racing sign-up), SignUp returns it: the address
// is proven either way.
func (s *Service) SignUp(ctx context.Context, email string) (*Account, error) {
	release, err := s.HoldMode()
	if err != nil {
		return nil, err
	}
	defer release()
	if !s.Public() {
		return nil, kernel.Conflict("this server is in Local mode, which has no other accounts")
	}
	addr := NormalizeEmail(email)
	if addr == "" {
		return nil, kernel.Invalid("%q is not an email address", email)
	}
	var out *Account
	err = s.d.Store.InTx(ctx, func(r Repo) error {
		var err error
		out, err = s.create(ctx, r, NewAccount{Email: addr, Role: RoleMember}, false)
		return err
	})
	if err == nil {
		s.signedUp.Add(1)
		return out, nil
	}
	// The address got an account meanwhile: an invite, or a racing sign-up
	// whose insert won (the unique address refused this one).
	if existing, gerr := s.d.Store.GetAccountByEmail(ctx, addr); gerr == nil {
		return existing, nil
	}
	return nil, err
}

// AcceptInvite makes the account an invite is for (sign-in's hook): sign-in
// has checked the person controls email, which must be the invited address,
// so the new account's email is verified at once.
func (s *Service) AcceptInvite(ctx context.Context, token, email, name string) (*Account, error) {
	release, err := s.HoldMode()
	if err != nil {
		return nil, err
	}
	defer release()
	if !s.Public() {
		return nil, kernel.Conflict("this server is in Local mode, which has no other accounts")
	}
	var out *Account
	err = s.d.Store.InTx(ctx, func(r Repo) error {
		inv, err := s.usableInvite(ctx, r, token)
		if err != nil {
			return err
		}
		if NormalizeEmail(email) != inv.Email {
			return kernel.Forbidden("this invite is for %s", inv.Email).WithFix("sign up with the address the invite was sent to")
		}
		if out, err = s.create(ctx, r, NewAccount{Email: inv.Email, Name: name, Role: inv.Role}, false); err != nil {
			return err
		}
		ok, err := r.AcceptInvite(ctx, inv.ID, out.ID, s.d.Clock.Now())
		if err == nil && !ok {
			err = errInviteOver() // used or cancelled, or its sender out, since it was read
		}
		return err
	})
	if err == nil {
		s.invited.Add(1)
	}
	return out, err
}

// SignedUp is how many accounts SignUp made since the server started (for
// metrics and alerts).
func (s *Service) SignedUp() int64 { return s.signedUp.Load() }

// Invited is how many accounts AcceptInvite made since the server started
// (for metrics).
func (s *Service) Invited() int64 { return s.invited.Load() }
