package access

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// RequestDevice is a new phone or browser asking to connect. The code is
// shown on it; the secret stays with it and proves it asked. A code names one
// live request: a new code is drawn while it is taken, and the store's unique
// index settles two requests drawing the same one at once.
func (s *Service) RequestDevice(ctx context.Context, in DeviceAsk) (DeviceRequestOutput, error) {
	install, err := installHash(in.InstallID)
	if err != nil {
		return DeviceRequestOutput{}, err
	}
	secret := kernel.NewSecret("")
	now := s.clock.Now()
	d := &DeviceRequest{ID: kernel.NewID("dr"), SecretHash: kernel.HashSecret(secret),
		Name: deviceName(in.Name), Status: DeviceRequestPending, InstallHash: install, Kind: deviceKind(in.Kind),
		Where: clip(in.Where, 64), CreatedAt: now, ExpiresAt: now.Add(DeviceRequestTTL)}
	for range codeTries {
		err = s.requestTx(ctx, d.ID, func(r Repo) error { return s.storeRequest(ctx, r, d, now) })
		if !kernel.Is(err, kernel.KindConflict) {
			break
		}
	}
	if err != nil {
		return DeviceRequestOutput{}, err
	}
	return DeviceRequestOutput{RequestID: d.ID, Code: d.Code, Secret: secret, Expires: kernel.Millis(d.ExpiresAt),
		ExpiresIn: int(DeviceRequestTTL / time.Second)}, nil
}

// codeTries is how many codes a request draws before giving up; with a few
// thousand live codes among 27^6, a second draw is already rare.
const codeTries = 5

// maxWaitingDevices caps the requests waiting at once across the server, so
// a flood can't fill the table or crowd the code space.
const maxWaitingDevices = 5000

// storeRequest stores d with a code no live request has, replacing the
// requests its install still has open.
func (s *Service) storeRequest(ctx context.Context, r Repo, d *DeviceRequest, now time.Time) error {
	if err := r.DeleteDeviceRequestsBefore(ctx, now.Add(-DeviceRequestTTL)); err != nil {
		return err
	}
	if d.InstallHash != "" {
		if err := r.CancelDeviceRequestsFrom(ctx, d.InstallHash); err != nil {
			return err
		}
	}
	waiting, err := r.CountWaitingDeviceRequests(ctx, now)
	if err != nil {
		return err
	}
	if waiting >= maxWaitingDevices {
		return kernel.RateLimited(time.Minute)
	}
	n := accessdomain.ShortCode
	if !s.isLocal() {
		n = accessdomain.LongCode
	}
	for range codeTries {
		d.Code = accessdomain.NewCode(n)
		taken, err := r.DeviceRequestCodeTaken(ctx, d.Code)
		if err != nil {
			return err
		}
		if !taken {
			return r.CreateDeviceRequest(ctx, d)
		}
	}
	return kernel.Unavailable("too many devices are waiting to connect").WithFix("try again in a minute")
}

// CancelDevice is the new device backing out: its request can no longer be
// approved, and an approval it never collected is dropped.
func (s *Service) CancelDevice(ctx context.Context, id, secret string) error {
	return s.requestTx(ctx, id, func(r Repo) error {
		d, err := r.GetDeviceRequest(ctx, id)
		if err != nil {
			return err
		}
		if !kernel.SecretEqual(d.SecretHash, kernel.HashSecret(secret)) {
			return kernel.Forbidden("wrong device secret")
		}
		if d.Status != DeviceRequestPending && d.Status != DeviceRequestApproved {
			return nil
		}
		from := d.Status
		d.Status = DeviceRequestCancelled
		return r.UpdateDeviceRequest(ctx, d, from)
	})
}

// PendingDevices lists the devices waiting for approval in Local mode. In
// Public mode nobody is shown other people's requests: a request is found
// only by its code (LookupDevice).
func (s *Service) PendingDevices(ctx context.Context) (PendingDeviceList, error) {
	out := PendingDeviceList{Requests: []PendingDevice{}}
	if !s.isLocal() {
		return out, nil
	}
	rows, err := s.store.ListPendingDeviceRequests(ctx, s.clock.Now())
	if err != nil {
		return out, err
	}
	for _, d := range rows {
		out.Requests = append(out.Requests, pendingDevice(&d))
	}
	return out, nil
}

// LookupDevice is the device waiting with code, for the person about to
// approve it to check. Wrong codes count against them.
func (s *Service) LookupDevice(ctx context.Context, p *accessdomain.Principal, code string) (PendingDevice, error) {
	if err := s.mayApprove(p); err != nil {
		return PendingDevice{}, err
	}
	guessed, err := s.takeGuess(p.Owner)
	if err != nil {
		return PendingDevice{}, err
	}
	d, err := s.pendingByCode(ctx, s.store, accessdomain.NormalizeCode(code))
	if err = guessed(err); err != nil {
		return PendingDevice{}, err
	}
	return pendingDevice(d), nil
}

// ApproveDevice approves the device showing code. In Local mode the owner
// does, from a trusted device or the server console. In Public mode any
// signed-in person does, from a signed-in device, and the new device signs
// in to their account.
func (s *Service) ApproveDevice(ctx context.Context, p *accessdomain.Principal, code string) (TrustedDeviceView, error) {
	var out TrustedDeviceView
	err := s.decideDevice(ctx, p, code, func(d *DeviceRequest) {
		// The device itself is created when the phone collects the approval
		// (claimDevice), so approving an attempt the phone already gave up on
		// leaves no extra device behind.
		now := s.clock.Now()
		d.Status, d.Owner = DeviceRequestApproved, p.Owner
		if s.isLocal() {
			d.DeviceID = kernel.NewID("dv")
		} else {
			d.DeviceID, d.ApprovedBy = kernel.NewID("d"), p.DeviceID
		}
		out = TrustedDeviceView{ID: d.DeviceID, Name: d.Name, Kind: d.Kind, CreatedAt: kernel.Millis(now), LastSeenAt: kernel.Millis(now)}
	})
	return out, err
}

// DenyDevice refuses the device showing code; it is told so when it asks.
func (s *Service) DenyDevice(ctx context.Context, p *accessdomain.Principal, code string) error {
	return s.decideDevice(ctx, p, code, func(d *DeviceRequest) { d.Status = DeviceRequestDenied })
}

// decideDevice runs decide on the pending request with code and stores it in
// one transaction. Wrong codes count against the person deciding.
func (s *Service) decideDevice(ctx context.Context, p *accessdomain.Principal, code string, decide func(*DeviceRequest)) error {
	if err := s.mayApprove(p); err != nil {
		return err
	}
	guessed, err := s.takeGuess(p.Owner)
	if err != nil {
		return err
	}
	code = accessdomain.NormalizeCode(code)
	return guessed(s.requestTx(ctx, code, func(r Repo) error {
		if err := r.LockOwner(ctx, p.Owner); err != nil {
			return err
		}
		// Whoever decides may have been signed out since the call came in.
		by, _ := p.Client()
		if by != "" {
			if _, err := approverSignedIn(ctx, r, p.Owner, by, s.clock.Now()); err != nil {
				return err
			}
		}
		d, err := s.pendingByCode(ctx, r, code)
		if err != nil {
			return err
		}
		decide(d)
		if d.Status == DeviceRequestApproved && d.ApprovedBy == "" && by != "" {
			if err := r.RecordLocalApproval(ctx, d, by); err != nil {
				return err
			}
		}
		return r.UpdateDeviceRequest(ctx, d, DeviceRequestPending)
	}))
}

// mayApprove says who decides on a new device: the owner or an admin in Local
// mode; in Public mode a person on a signed-in device, which the new sign-in
// is recorded against.
func (s *Service) mayApprove(p *accessdomain.Principal) error {
	switch {
	case p == nil || !p.Person():
		return kernel.Forbidden("only a signed-in person can approve a device").WithFix("sign in on the web or the app")
	case s.isLocal() && !p.Admin():
		return kernel.Forbidden("only the owner can approve a device").WithFix("ask the server's owner")
	case !s.isLocal() && p.DeviceID == "":
		return kernel.Forbidden("this sign-in can't approve a device").WithFix("sign in again, then approve the device")
	}
	return nil
}

func (s *Service) pendingByCode(ctx context.Context, r DeviceRepo, code string) (*DeviceRequest, error) {
	d, err := r.GetPendingDeviceRequestByCode(ctx, code)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.NotFound("no device is waiting with code %s", code).WithFix("check the code on the new device; codes last 10 minutes")
	}
	if err != nil {
		return nil, err
	}
	if d.Expired(s.clock.Now()) {
		return nil, kernel.Conflict("code %s expired", code).WithFix("ask to connect again on the new device for a new code")
	}
	return d, nil
}

// PollDevice is the new device checking on its request. Its sign-in is
// returned on the first poll after approval and never again.
func (s *Service) PollDevice(ctx context.Context, id, secret string) (DevicePoll, error) {
	var out DevicePoll
	batch := s.pub.Batch()
	err := eventlog.InTx(ctx, batch, s.store.InTx, func(r Repo) error {
		d, err := r.GetDeviceRequest(ctx, id)
		if err != nil {
			return err
		}
		if !kernel.SecretEqual(d.SecretHash, kernel.HashSecret(secret)) {
			return kernel.Forbidden("wrong device secret")
		}
		out, err = s.claimDevice(ctx, r, batch, d)
		return err
	})
	if err != nil {
		return DevicePoll{}, err
	}
	if out.signin != nil && s.notices != nil {
		// Best effort: the device is signed in whether or not the email goes.
		_ = s.notices.ApprovedByCode(ctx, *out.signin)
	}
	return out, nil
}

// claimDevice answers a poll on d, signing the device in the first time it
// is collected after approval.
func (s *Service) claimDevice(ctx context.Context, r Repo, b *eventlog.Batch, d *DeviceRequest) (DevicePoll, error) {
	if d.Status == DeviceRequestApproved {
		// The account's lock first, as everything that ends a sign-in takes it;
		// then the request again: its approver may have signed out meanwhile.
		if err := r.LockOwner(ctx, d.Owner); err != nil {
			return DevicePoll{}, err
		}
		var err error
		if d, err = r.GetDeviceRequest(ctx, d.ID); err != nil {
			return DevicePoll{}, err
		}
	}
	now := s.clock.Now()
	switch {
	case d.Status == DeviceRequestClaimed:
		return DevicePoll{}, kernel.Conflict("this device already connected").WithFix("ask to connect again")
	case d.Status == DeviceRequestDenied || d.Status == DeviceRequestCancelled:
		return pollStatus(DeviceDenied), nil
	case d.Expired(now):
		return pollStatus(DeviceExpired), nil
	case d.Status == DeviceRequestPending:
		return pollStatus(DevicePending), nil
	}
	local := s.isLocal()
	by, err := s.mayCollect(ctx, r, d, local, now)
	if kernel.Is(err, kernel.KindUnauthorized) {
		d.Status = DeviceRequestDenied
		return pollStatus(DeviceDenied), r.UpdateDeviceRequest(ctx, d, DeviceRequestApproved)
	}
	if err != nil {
		return DevicePoll{}, err
	}
	// Claimed before anything else: the device it replaces may have approved it.
	d.Status = DeviceRequestClaimed
	if err := r.UpdateDeviceRequest(ctx, d, DeviceRequestApproved); err != nil {
		return DevicePoll{}, err
	}
	if local {
		return s.claimTrusted(ctx, r, b, d, now)
	}
	return s.claimSignin(ctx, r, b, d, by, now)
}

// claimTrusted makes d a trusted device with its long web session (Local
// mode). An older device from the same install is replaced, so connecting a
// phone again leaves one row for it. The owner's open apps are told, because
// the device is listed only from now on.
func (s *Service) claimTrusted(ctx context.Context, r Repo, b *eventlog.Batch, d *DeviceRequest, now time.Time) (DevicePoll, error) {
	if d.InstallHash != "" {
		olds, err := r.ListTrustedDevices(ctx, d.Owner)
		if err != nil {
			return DevicePoll{}, err
		}
		for _, old := range olds {
			if old.InstallHash != d.InstallHash {
				continue
			}
			if err := r.RemoveTrustedDevice(ctx, d.Owner, old.ID, now); err != nil {
				return DevicePoll{}, err
			}
		}
	}
	dev := &TrustedDevice{ID: d.DeviceID, Owner: d.Owner, Name: d.Name, Kind: d.Kind, InstallHash: d.InstallHash, CreatedAt: now, LastSeenAt: now}
	if err := r.CreateTrustedDevice(ctx, dev); err != nil {
		return DevicePoll{}, err
	}
	token := kernel.NewSecret(accessdomain.PrefixWebSession)
	expires := now.Add(DeviceSessionTTL)
	ws := &accessdomain.WebSession{TokenHash: kernel.HashSecret(token), Owner: d.Owner, DeviceID: d.DeviceID, CreatedAt: now, ExpiresAt: expires}
	if err := r.CreateWebSession(ctx, ws); err != nil {
		return DevicePoll{}, err
	}
	changed := eventlogdomain.Event{Owner: d.Owner, Kind: eventlogdomain.EventDeviceChanged, RefID: d.DeviceID, At: now}
	if _, err := b.Append(ctx, r, changed); err != nil {
		return DevicePoll{}, err
	}
	out := DevicePollOutput{Status: DeviceApproved, DeviceID: d.DeviceID, Token: token, Expires: kernel.Millis(expires),
		ExpiresIn: int(DeviceSessionTTL / time.Second)}
	return DevicePoll{Out: out, Cookie: token, CookieUntil: expires}, nil
}

// claimSignin signs d in to the account that approved it (Public mode): a
// browser gets a session, a phone its access and refresh tokens. The new one
// is its own client, but it ends no later than the sign-in of by, which
// approved it, and never renews past it, so approving a device can't stretch
// a sign-in, a stolen one included.
func (s *Service) claimSignin(ctx context.Context, r Repo, b *eventlog.Batch, d *DeviceRequest, by *accessdomain.Device, now time.Time) (DevicePoll, error) {
	acct, err := r.Account(ctx, d.Owner)
	if err != nil {
		return DevicePoll{}, err
	}
	dev := &accessdomain.Device{ID: d.DeviceID, Account: d.Owner, Kind: accessdomain.DeviceBrowser, Name: d.Name, Where: d.Where,
		Method: by.Method, CreatedAt: now, LastUsedAt: now, ApprovedBy: by.ID}
	wanted := now.Add(accessdomain.WebSessionTTL)
	if d.Kind == DeviceKindPhone {
		dev.Kind, wanted = accessdomain.DeviceApp, now.Add(accessdomain.AppRefreshTTL)
	}
	dev.ExpiresAt = earliest(accessdomain.Until(by.Method == MethodSSO, now, wanted), by.ExpiresAt)
	dev.Idle = by.Idle
	out := DevicePoll{Out: DevicePollOutput{Status: DeviceApproved, DeviceID: dev.ID, Account: accountLabel(acct)},
		signin: &CodeApproval{Account: d.Owner, Device: dev.Name, Where: dev.Where, By: by.Name}}
	refresh := ""
	if dev.Kind == accessdomain.DeviceApp {
		out.Out.Token, refresh = kernel.NewSecret(accessdomain.PrefixAppAccess), kernel.NewSecret(accessdomain.PrefixRefresh)
		out.Out.RefreshToken = refresh
		dev.TokenExpiresAt = earliest(now.Add(accessdomain.AppAccessTTL), dev.ExpiresAt)
	} else {
		out.Out.Token = kernel.NewSecret(accessdomain.PrefixWebSession)
		dev.TokenExpiresAt = dev.ExpiresAt
		out.Cookie, out.CookieUntil = out.Out.Token, dev.CookieUntil()
	}
	dev.TokenHash = kernel.HashSecret(out.Out.Token)
	out.Out.Expires, out.Out.ExpiresIn = kernel.Millis(dev.TokenExpiresAt), int(dev.TokenExpiresAt.Sub(now)/time.Second)
	if err := s.addApproved(ctx, r, b, dev, by, refresh); err != nil {
		return DevicePoll{}, err
	}
	return out, nil
}

func earliest(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// accountLabel is how a new device names the account it joined.
func accountLabel(a *Account) string {
	if a.Email != "" {
		return a.Email
	}
	return a.Name
}

// addApproved stores a device approved by code from by, logs the sign-in on
// the account's security log as one by code and tells the account's apps.
func (s *Service) addApproved(ctx context.Context, r Repo, b *eventlog.Batch, dev, by *accessdomain.Device, refresh string) error {
	if err := r.CreateSigninDevice(ctx, dev); err != nil {
		return err
	}
	if refresh != "" {
		rt := &RefreshToken{TokenHash: kernel.HashSecret(refresh), DeviceID: dev.ID, Account: dev.Account,
			CreatedAt: dev.CreatedAt, ExpiresAt: dev.ExpiresAt}
		if err := r.CreateRefreshToken(ctx, rt); err != nil {
			return err
		}
	}
	entry := &SecurityEntry{ID: kernel.NewID("sl"), Account: dev.Account, At: dev.CreatedAt, Kind: LogSignin, Method: MethodCode,
		Device: dev.Name, Where: dev.Where, Detail: "approved by code on " + by.Name}
	if err := r.AppendSecurity(ctx, entry); err != nil {
		return err
	}
	_, err := b.Append(ctx, r, eventlogdomain.Event{Owner: dev.Account, Kind: eventlogdomain.EventDeviceSignedIn, RefID: dev.ID, At: dev.CreatedAt})
	return err
}

func pollStatus(status string) DevicePoll { return DevicePoll{Out: DevicePollOutput{Status: status}} }

func pendingDevice(d *DeviceRequest) PendingDevice {
	return PendingDevice{ID: d.ID, Name: d.Name, Code: d.Code, Kind: deviceKind(d.Kind), Where: d.Where,
		CreatedAt: kernel.Millis(d.CreatedAt), Expires: kernel.Millis(d.ExpiresAt)}
}

// Devices lists the approved devices.
func (s *Service) Devices(ctx context.Context, p *accessdomain.Principal) (TrustedDeviceList, error) {
	may, err := rightsFor(ctx, s.store, p)
	if err != nil {
		return TrustedDeviceList{}, err
	}
	var own []string
	if !may.all {
		approvals, err := s.store.ListDeviceApprovals(ctx, p.Owner)
		if err != nil {
			return TrustedDeviceList{}, err
		}
		own = approvals[may.caller]
	}
	rows, err := s.store.ListTrustedDevices(ctx, p.Owner)
	if err != nil {
		return TrustedDeviceList{}, err
	}
	out := TrustedDeviceList{Devices: []TrustedDeviceView{}}
	for _, d := range rows {
		out.Devices = append(out.Devices, TrustedDeviceView{ID: d.ID, Name: d.Name, Kind: d.Kind, CreatedAt: kernel.Millis(d.CreatedAt),
			LastSeenAt: kernel.Millis(d.LastSeenAt), EndRefused: d.ID != p.WebDevice && !may.all && !slices.Contains(own, d.ID)})
	}
	return out, nil
}

// requestTx runs fn on device requests. In Local mode the owner's devices are
// told, so their waiting list refreshes. In Public mode there is no list, and
// a call that needs no sign-in must not write to anyone's events.
func (s *Service) requestTx(ctx context.Context, ref string, fn func(Repo) error) error {
	if !s.isLocal() {
		return s.store.InTx(ctx, fn)
	}
	return s.deviceTx(ctx, ref, fn)
}

// deviceTx runs fn in a transaction with a device event for the owner, so
// trusted devices refresh their list. Before setup there is no owner to tell.
func (s *Service) deviceTx(ctx context.Context, ref string, fn func(Repo) error) error {
	batch := s.pub.Batch()
	return eventlog.InTx(ctx, batch, s.store.InTx, func(r Repo) error {
		if err := fn(r); err != nil {
			return err
		}
		o, err := r.GetOwner(ctx)
		if kernel.Is(err, kernel.KindNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = batch.Append(ctx, r, eventlogdomain.Event{Owner: o.ID, Kind: eventlogdomain.EventDeviceChanged, RefID: ref, At: s.clock.Now()})
		return err
	})
}

// installHash is what is kept of the id an install sent: enough to match its
// next request, useless to anyone reading the database.
func installHash(id string) (string, error) {
	id = strings.TrimSpace(id)
	switch {
	case id == "":
		return "", nil
	case len(id) < 16 || len(id) > 128:
		return "", kernel.Invalid("install_id must be 16 to 128 characters").WithFix("send the random id this install keeps, or leave it out")
	}
	return kernel.HashSecret(id), nil
}

// deviceKind keeps a known kind; anything else is unknown (""), and signs
// in as a browser does.
func deviceKind(kind string) string {
	if kind == DeviceKindPhone || kind == DeviceKindBrowser {
		return kind
	}
	return ""
}
