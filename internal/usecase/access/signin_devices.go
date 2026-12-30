package access

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// securityLogLength is how many entries the security log shows.
const securityLogLength = 200

// Devices lists where the account is signed in, marking the caller's device
// and naming the device that approved one by code: "this device" for the
// caller's, and "another device" for one with no name of its own.
func (s *Signin) Devices(ctx context.Context, p *accessdomain.Principal) (SigninDeviceList, error) {
	now := s.d.Clock.Now()
	ds, err := s.d.Store.ListSigninDevices(ctx, p.Owner, now)
	out := SigninDeviceList{Devices: make([]SigninDevice, 0, len(ds))}
	names := make(map[string]string, len(ds))
	for _, d := range ds {
		if d.Name != accessdomain.UnnamedDevice {
			names[d.ID] = d.Name
		}
	}
	names[p.DeviceID] = "this device"
	for _, d := range ds {
		if !d.SignedIn(now) {
			continue
		}
		v := SigninDevice{ID: d.ID, Name: d.Name, Kind: d.Kind, Where: d.Where, Method: d.Method,
			CreatedAt: kernel.Millis(d.CreatedAt), LastUsedAt: kernel.Millis(d.LastUsedAt), Current: d.ID == p.DeviceID}
		if d.ApprovedBy != "" {
			v.ApprovedBy = cmp.Or(names[d.ApprovedBy], "another device")
		}
		out.Devices = append(out.Devices, v)
	}
	return out, err
}

// EndDevice signs one of the account's devices out.
func (s *Signin) EndDevice(ctx context.Context, p *accessdomain.Principal, id string) error {
	return s.inTx(ctx, func(r Repo, b *eventlog.Batch) error {
		if err := r.LockOwner(ctx, p.Owner); err != nil {
			return err
		}
		d, err := r.GetSigninDevice(ctx, id)
		if kernel.Is(err, kernel.KindNotFound) || err == nil && d.Account != p.Owner {
			err = kernel.NotFound("no signed-in device %s", id)
		}
		if err != nil {
			return err
		}
		if d.EndedAt != nil {
			return nil
		}
		now := s.d.Clock.Now()
		kind := LogDeviceEnded
		if id == p.DeviceID {
			kind = LogSignout
			_, err = r.EndSigninDevice(ctx, p.Owner, id, now)
		} else {
			err = endDeviceTree(ctx, r, p, id, now)
		}
		if err != nil {
			return err
		}
		if err := s.log(ctx, r, p.Owner, kind, d, ""); err != nil {
			return err
		}
		return s.tellEnded(ctx, r, b, p.Owner, id)
	})
}

// EndOtherDevices signs out everywhere but the caller's device, unless the
// caller's device was approved by code. An app
// device handed off from a browser is detached from that parent first, so
// signing the browser out does not end the app that asked. Devices approved in
// Local mode go too, whatever mode the server is in now: they stay signed in
// when it changes. So does an approval no device has collected yet.
func (s *Signin) EndOtherDevices(ctx context.Context, p *accessdomain.Principal) error {
	return s.inTx(ctx, func(r Repo, b *eventlog.Batch) error {
		if err := r.LockOwner(ctx, p.Owner); err != nil {
			return err
		}
		now := s.d.Clock.Now()
		callers := &readOnce{parentReader: r}
		// Otherwise someone handed a device by mistake could sign the account's
		// owner out of every device they could notice it from.
		byCode, err := approvedByCode(ctx, callers, p.DeviceID)
		if err != nil {
			return err
		}
		if byCode {
			return kernel.Forbidden("a device approved by code can't sign out your other devices").
				WithFix("sign in on this device with a passkey or an emailed code, or do it from another device")
		}
		// The caller may have been signed out since the call came in: then it stays so, and ends nobody else.
		holds, err := signInHolds(ctx, callers, p.SignIn(), now)
		if err != nil {
			return err
		}
		if !holds {
			return kernel.Unauthorized("signed out").WithFix("sign in again")
		}
		if p.DeviceID != "" {
			if err := r.ClearSigninDeviceParent(ctx, p.Owner, p.DeviceID); err != nil {
				return err
			}
		}
		n, err := r.EndOtherSigninDevices(ctx, p.Owner, p.DeviceID, now)
		if err != nil {
			return err
		}
		approved, err := endOtherApproved(ctx, r, p, now)
		if err != nil {
			return err
		}
		if n+approved == 0 {
			return nil
		}
		if err := s.log(ctx, r, p.Owner, LogDeviceEnded, nil, "everywhere else"); err != nil {
			return err
		}
		return s.tellEnded(ctx, r, b, p.Owner, "")
	})
}

// endOtherApproved removes the devices approved in Local mode but the caller's,
// and cancels what was approved but not collected. It returns how many it removed.
func endOtherApproved(ctx context.Context, r Repo, p *accessdomain.Principal, now time.Time) (int, error) {
	if err := r.CancelApprovedDeviceRequests(ctx, p.Owner); err != nil {
		return 0, err
	}
	devices, err := r.ListTrustedDevices(ctx, p.Owner)
	if err != nil {
		return 0, err
	}
	n := 0
	for i := range devices {
		if devices[i].ID == p.WebDevice {
			continue
		}
		err := r.RemoveTrustedDevice(ctx, p.Owner, devices[i].ID, now)
		if kernel.Is(err, kernel.KindNotFound) {
			continue // removed meanwhile: the others still go
		}
		if err != nil {
			return 0, err
		}
		n++
	}
	return n, nil
}

// tellEnded tells the account's other apps that a device was signed out, so
// an open list of devices drops it. id is empty for several at once.
func (s *Signin) tellEnded(ctx context.Context, r Repo, b *eventlog.Batch, account kernel.OwnerID, id string) error {
	_, err := b.Append(ctx, r, eventlogdomain.Event{Owner: account, Kind: eventlogdomain.EventDeviceChanged, RefID: id, At: s.d.Clock.Now()})
	return err
}

// Signout ends the device a token belongs to; an unknown token is no error.
func (s *Signin) Signout(ctx context.Context, token string) error {
	d, err := s.d.Store.GetSigninDeviceByToken(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) {
		// A Local-mode device's web session: logging out ends it here too.
		return s.d.Store.InTx(ctx, func(r Repo) error {
			ws, err := r.GetWebSession(ctx, kernel.HashSecret(token))
			if kernel.Is(err, kernel.KindNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := r.LockOwner(ctx, ws.Owner); err != nil {
				return err
			}
			return r.DeleteWebSession(ctx, ws.TokenHash, s.d.Clock.Now())
		})
	}
	if err != nil {
		return err
	}
	return s.EndDevice(ctx, &accessdomain.Principal{Owner: d.Account, DeviceID: d.ID}, d.ID)
}

// SecurityLog is the account's security log, newest first.
func (s *Signin) SecurityLog(ctx context.Context, account kernel.OwnerID) (SecurityLog, error) {
	es, err := s.d.Store.SecurityLog(ctx, account, securityLogLength)
	out := SecurityLog{Entries: make([]SecurityEntryView, 0, len(es))}
	for _, e := range es {
		out.Entries = append(out.Entries, SecurityEntryView{ID: e.ID, At: kernel.Millis(e.At), Kind: e.Kind, Method: e.Method,
			Device: e.Device, Where: e.Where, Detail: e.Detail})
	}
	return out, err
}

// Settings are the server's sign-in settings, without the SSO secret.
func (s *Signin) Settings(ctx context.Context) (SigninSettings, error) {
	st, err := s.settings(ctx, s.d.Store)
	if err != nil {
		return SigninSettings{}, err
	}
	return s.view(ctx, st)
}

// view is the settings as an admin sees them, with whether the owner has a
// password to sign in with.
func (s *Signin) view(ctx context.Context, st Settings) (SigninSettings, error) {
	v := st.View(s.mailReady(), s.RedirectURI())
	o, err := s.d.Store.GetOwner(ctx)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return SigninSettings{}, err
	}
	v.OwnerPassword = err == nil && o.PasswordHash != ""
	if s.localMode() {
		on := s.homePassword(st)
		v.HomePassword = &on
		v.HomePasswordLocked = s.d.HomePassword != nil
		v.HomePasswordBlocked = s.d.HomePasswordBlocked
	}
	if !v.OwnerPassword || o.EmailSetup {
		return v, nil
	}
	v.OwnerPasswordOnly, err = s.withoutPasskey(ctx, o.ID)
	return v, err
}

// SetSettings replaces the sign-in settings and logs who did it. They are the
// whole server's, so only the owner or an admin changes them.
func (s *Signin) SetSettings(ctx context.Context, p *accessdomain.Principal, in SigninSettings) (SigninSettings, error) {
	return s.saveSettings(ctx, p, func(_ Repo, cur Settings) (Settings, error) { return cur.Apply(in, s.d.AllowHTTPIssuer) })
}

// ChangeSettings changes only the settings c names, so an admin's old page
// never undoes what another admin changed since.
func (s *Signin) ChangeSettings(ctx context.Context, p *accessdomain.Principal, c SigninSettingsChange) (SigninSettings, error) {
	return s.saveSettings(ctx, p, func(_ Repo, cur Settings) (Settings, error) { return cur.Apply(cur.with(c), s.d.AllowHTTPIssuer) })
}

func (s *Signin) saveSettings(ctx context.Context, p *accessdomain.Principal, change func(Repo, Settings) (Settings, error)) (SigninSettings, error) {
	if !p.Admin() {
		return SigninSettings{}, errNotSigninAdmin()
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	var next Settings
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		if err := checkStillAdmin(ctx, r, p.Owner); err != nil {
			return err
		}
		cur, err := s.settings(ctx, r)
		if err != nil {
			return err
		}
		if next, err = change(r, cur); err != nil {
			return err
		}
		raw, err := jsonBytes(next)
		if err != nil {
			return err
		}
		if err := r.SaveSigninSettings(ctx, raw, s.d.Clock.Now()); err != nil {
			return err
		}
		return s.log(ctx, r, p.Owner, LogSettingsChanged, nil, "")
	})
	if err != nil {
		return SigninSettings{}, err
	}
	return s.view(ctx, next)
}

// checkStillAdmin reads the account again: the request may have come in while
// it was still an admin. The owner always is one; another admin's account is
// locked and read once more, so that it stays one until the change is stored.
func checkStillAdmin(ctx context.Context, r Repo, id kernel.OwnerID) error {
	role, err := adminRole(ctx, r, id)
	if err != nil || role == AccountOwner {
		return err
	}
	if err := r.LockOwner(ctx, id); err != nil {
		return err
	}
	_, err = adminRole(ctx, r, id)
	return err
}

// adminRole is the role of an account that is an admin or the owner now; it
// refuses every other.
func adminRole(ctx context.Context, r Repo, id kernel.OwnerID) (AccountRole, error) {
	a, err := r.Account(ctx, id)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return "", err
	}
	if err != nil || a.Suspended || a.Role != AccountOwner && a.Role != AccountAdmin {
		return "", errNotSigninAdmin()
	}
	return a.Role, nil
}

func errNotSigninAdmin() error {
	return kernel.Forbidden("only admins change how people sign in").WithFix("ask the server's owner or an admin")
}

// RequestMe describes the person just authenticated for this request. Unlike
// Me it must not be used after changing the account or on a later request.
func (s *Signin) RequestMe(ctx context.Context, p *accessdomain.Principal) (account.Me, error) {
	d := p.Details
	if d == nil {
		return s.Me(ctx, p)
	}
	return s.describeMe(ctx, p, &Account{ID: p.Owner, Role: AccountRole(p.Role), Email: d.Email, PendingEmail: d.PendingEmail, Name: d.Name})
}

// Me describes the signed-in account, and says whether to offer it a passkey.
func (s *Signin) Me(ctx context.Context, p *accessdomain.Principal) (account.Me, error) {
	acct, err := s.account(ctx, p.Owner)
	if err != nil {
		return account.Me{}, err
	}
	return s.describeMe(ctx, p, acct)
}

func (s *Signin) describeMe(ctx context.Context, p *accessdomain.Principal, acct *Account) (account.Me, error) {
	offer, err := s.offerPasskey(ctx, p, acct)
	return account.Me{OwnerID: string(p.Owner), Role: string(acct.Role), Name: acct.Name, Email: acct.Email, PendingEmail: acct.PendingEmail, NeedsPasskey: offer}, err
}

// offerPasskey reports whether to offer an account its first passkey: only
// where a passkey could sign it in, and only while this sign-in may add one,
// so the offer never leads to a refusal. A Local server never offers it: a
// passkey there ends the owner's sign-in with the password alone.
func (s *Signin) offerPasskey(ctx context.Context, p *accessdomain.Principal, acct *Account) (bool, error) {
	if s.d.Passkeys == nil || s.localMode() {
		return false, nil
	}
	st, err := s.settings(ctx, s.d.Store)
	if err != nil || !st.Allows(MethodPasskey, acct.Role) {
		return false, err
	}
	without, err := s.withoutPasskey(ctx, acct.ID)
	if err != nil || !without {
		return false, err
	}
	err = s.SecurityChange(ctx, p)
	if kernel.Is(err, kernel.KindForbidden) {
		return false, nil
	}
	return err == nil, err
}

// freshSignIn is how recent a sign-in must be for a step that can't be
// undone, such as deleting the account.
const freshSignIn = 10 * time.Minute

// RecentSignIn refuses unless p signed in within freshSignIn, with a
// passkey, an emailed code or link, or SSO: the person proves again that
// they are at the keyboard before something that can't be undone.
func (s *Signin) RecentSignIn(ctx context.Context, p *accessdomain.Principal) error {
	again := kernel.Forbidden("this needs a sign-in from the last 10 minutes").
		WithFix("sign in again (passkey or emailed code), then try straight away")
	if p.DeviceID == "" {
		return again
	}
	// An app handed a sign-in by a browser is as fresh as that browser's
	// sign-in, not as new as the handoff: follow the chain
	// to the sign-in the person made.
	id := p.DeviceID
	for hops := 0; hops < 4; hops++ {
		d, err := s.d.Store.GetSigninDevice(ctx, id)
		if kernel.Is(err, kernel.KindNotFound) {
			return again
		}
		if err != nil {
			return err
		}
		if d.Account != p.Owner || d.ApprovedBy != "" {
			return again // approved by code: nobody proved who they are on this device
		}
		switch {
		case d.Parent == "":
			if s.d.Clock.Now().Sub(d.CreatedAt) > freshSignIn {
				return again
			}
			return nil
		case strings.HasPrefix(d.Parent, accessdomain.ParentWebSession):
			return again // handed from a Local-mode device session: no sign-in to date it by
		}
		id = d.Parent
	}
	return again
}

// EndAll signs owner out of every browser and phone, for an account an
// admin disabled.
func (s *Signin) EndAll(ctx context.Context, owner kernel.OwnerID) error {
	return s.d.Store.InTx(ctx, func(r Repo) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		now := s.d.Clock.Now()
		n, err := r.EndOtherSigninDevices(ctx, owner, "", now)
		if err != nil {
			return err
		}
		approved, err := endOtherApproved(ctx, r, &accessdomain.Principal{Owner: owner}, now)
		if err != nil || n+approved == 0 {
			return err
		}
		return s.log(ctx, r, owner, LogDeviceEnded, nil, "account disabled")
	})
}

// MailReady reports whether the server can send email.
func (s *Signin) MailReady() bool { return s.mailReady() }
