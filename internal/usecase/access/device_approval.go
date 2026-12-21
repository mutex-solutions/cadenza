package access

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// RequestDevice is a new phone or browser asking to connect; kind says
// which (DeviceKindPhone or DeviceKindBrowser). The code is shown on it;
// the secret stays with it and proves it asked.
func (s *Service) RequestDevice(ctx context.Context, name, kind string) (DeviceRequestOutput, error) {
	if err := s.requireLocal(); err != nil {
		return DeviceRequestOutput{}, err
	}
	secret := kernel.NewSecret("")
	now := s.clock.Now()
	d := &DeviceRequest{ID: kernel.NewID("dr"), Code: accessdomain.NewPairingCode(), SecretHash: kernel.HashSecret(secret),
		Name: deviceName(name), Kind: deviceKind(kind), Status: DeviceRequestPending, CreatedAt: now, ExpiresAt: now.Add(DeviceRequestTTL)}
	err := s.deviceTx(ctx, d.ID, func(r Repo) error {
		if err := supersedePending(ctx, r, d.Name, now); err != nil {
			return err
		}
		return r.CreateDeviceRequest(ctx, d)
	})
	if err != nil {
		return DeviceRequestOutput{}, err
	}
	return DeviceRequestOutput{RequestID: d.ID, Code: d.Code, Secret: secret, Expires: kernel.Millis(d.ExpiresAt)}, nil
}

// PendingDevices lists the devices waiting for approval.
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
		out.Requests = append(out.Requests, PendingDevice{ID: d.ID, Name: d.Name, Kind: d.Kind, Code: d.Code,
			CreatedAt: kernel.Millis(d.CreatedAt), Expires: kernel.Millis(d.ExpiresAt)})
	}
	return out, nil
}

// ApproveDevice approves the device showing code, from a trusted device or
// the server console.
func (s *Service) ApproveDevice(ctx context.Context, owner kernel.OwnerID, code string) (TrustedDeviceView, error) {
	var out TrustedDeviceView
	err := s.decideDevice(ctx, owner, code, func(_ Repo, d *DeviceRequest) error {
		// The device itself is created when the phone collects the approval
		// (claimDevice), so approving an attempt the phone already gave up on
		// leaves no extra device behind.
		now := s.clock.Now()
		d.Status, d.Owner, d.DeviceID = DeviceRequestApproved, owner, kernel.NewID("dv")
		out = TrustedDeviceView{ID: d.DeviceID, Name: d.Name, Kind: d.Kind, CreatedAt: kernel.Millis(now), LastSeenAt: kernel.Millis(now)}
		return nil
	})
	return out, err
}

// DenyDevice refuses the device showing code; it is told so when it asks.
func (s *Service) DenyDevice(ctx context.Context, owner kernel.OwnerID, code string) error {
	return s.decideDevice(ctx, owner, code, func(_ Repo, d *DeviceRequest) error {
		d.Status = DeviceRequestDenied
		return nil
	})
}

// decideDevice runs decide on the pending request with code and stores it,
// in one transaction with a device event. Wrong codes count against owner.
func (s *Service) decideDevice(ctx context.Context, owner kernel.OwnerID, code string, decide func(Repo, *DeviceRequest) error) error {
	if err := s.requireLocal(); err != nil {
		return err
	}
	if err := s.checkGuesses(owner); err != nil {
		return err
	}
	code = accessdomain.NormalizeCode(code)
	return s.wrongCode(owner, s.deviceTx(ctx, code, func(r Repo) error {
		d, err := r.GetPendingDeviceRequestByCode(ctx, code)
		if kernel.Is(err, kernel.KindNotFound) {
			return kernel.NotFound("no device is waiting with code %s", code).WithFix("check the code on the new device; codes last 10 minutes")
		}
		if err != nil {
			return err
		}
		if d.Expired(s.clock.Now()) {
			return kernel.Conflict("code %s expired", code).WithFix("ask to connect again on the new device for a new code")
		}
		if err := decide(r, d); err != nil {
			return err
		}
		return r.UpdateDeviceRequest(ctx, d, DeviceRequestPending)
	}))
}

// PollDevice is the new device checking on its request. Its sign-in is
// returned on the first poll after approval and never again.
func (s *Service) PollDevice(ctx context.Context, id, secret string) (DevicePollOutput, string, error) {
	if err := s.requireLocal(); err != nil {
		return DevicePollOutput{}, "", err
	}
	var out DevicePollOutput
	var token string
	err := s.store.InTx(ctx, func(r Repo) error {
		d, err := r.GetDeviceRequest(ctx, id)
		if err != nil {
			return err
		}
		if !kernel.SecretEqual(d.SecretHash, kernel.HashSecret(secret)) {
			return kernel.Forbidden("wrong device secret")
		}
		out, token, err = s.claimDevice(ctx, r, d)
		return err
	})
	return out, token, err
}

// claimDevice answers a poll on d, creating the device's web session the
// first time it is collected after approval.
func (s *Service) claimDevice(ctx context.Context, r Repo, d *DeviceRequest) (DevicePollOutput, string, error) {
	now := s.clock.Now()
	switch {
	case d.Status == DeviceRequestClaimed:
		return DevicePollOutput{}, "", kernel.Conflict("this device already connected").WithFix("ask to connect again")
	case d.Status == DeviceRequestDenied:
		return DevicePollOutput{Status: DeviceDenied}, "", nil
	case d.Status == DeviceRequestPending && d.Expired(now):
		return DevicePollOutput{Status: DeviceExpired}, "", nil
	case d.Status == DeviceRequestPending:
		return DevicePollOutput{Status: DevicePending}, "", nil
	}
	if d.Expired(now) {
		return DevicePollOutput{Status: DeviceExpired}, "", nil
	}
	dev := &TrustedDevice{ID: d.DeviceID, Owner: d.Owner, Name: d.Name, Kind: d.Kind, CreatedAt: now, LastSeenAt: now}
	if err := r.CreateTrustedDevice(ctx, dev); err != nil {
		return DevicePollOutput{}, "", err
	}
	token := kernel.NewSecret(accessdomain.PrefixWebSession)
	expires := now.Add(DeviceSessionTTL)
	ws := &accessdomain.WebSession{TokenHash: kernel.HashSecret(token), Owner: d.Owner, DeviceID: d.DeviceID, CreatedAt: now, ExpiresAt: expires}
	if err := r.CreateWebSession(ctx, ws); err != nil {
		return DevicePollOutput{}, "", err
	}
	d.Status = DeviceRequestClaimed
	if err := r.UpdateDeviceRequest(ctx, d, DeviceRequestApproved); err != nil {
		return DevicePollOutput{}, "", err
	}
	return DevicePollOutput{Status: DeviceApproved, DeviceID: d.DeviceID, Token: token, Expires: kernel.Millis(expires)}, token, nil
}

// Devices lists the approved devices.
func (s *Service) Devices(ctx context.Context, owner kernel.OwnerID) (TrustedDeviceList, error) {
	rows, err := s.store.ListTrustedDevices(ctx, owner)
	if err != nil {
		return TrustedDeviceList{}, err
	}
	out := TrustedDeviceList{Devices: []TrustedDeviceView{}}
	for _, d := range rows {
		out.Devices = append(out.Devices, TrustedDeviceView{ID: d.ID, Name: d.Name, Kind: d.Kind, CreatedAt: kernel.Millis(d.CreatedAt),
			LastSeenAt: kernel.Millis(d.LastSeenAt)})
	}
	return out, nil
}

// RemoveDevice signs an approved device out for good; it has to ask again.
func (s *Service) RemoveDevice(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.deviceTx(ctx, id, func(r Repo) error { return r.RemoveTrustedDevice(ctx, owner, id, s.clock.Now()) })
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

// supersedePending denies the older pending requests from a device with the
// same name: a phone that backs out of connecting and tries again replaces its
// earlier attempt, so the approve list shows one request and one code for it.
func supersedePending(ctx context.Context, r Repo, name string, now time.Time) error {
	rows, err := r.ListPendingDeviceRequests(ctx, now)
	if err != nil {
		return err
	}
	for _, old := range rows {
		if old.Name != name {
			continue
		}
		old.Status = DeviceRequestDenied
		if err := r.UpdateDeviceRequest(ctx, &old, DeviceRequestPending); err != nil {
			return err
		}
	}
	return nil
}
