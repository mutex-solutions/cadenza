package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func toTrustedDevice(d db.TrustedDevice) access.TrustedDevice {
	return access.TrustedDevice{ID: d.ID, Owner: kernel.OwnerID(d.OwnerID), Name: d.Name, Kind: d.Kind, CreatedAt: tm(d.CreatedAt),
		LastSeenAt: tm(d.LastSeenAt), RemovedAt: nullTime(d.RemovedAt), InstallHash: d.InstallHash}
}

func (r *repo) CreateTrustedDevice(ctx context.Context, d *access.TrustedDevice) error {
	return wrap(r.q.CreateTrustedDevice(ctx, db.CreateTrustedDeviceParams{ID: d.ID, OwnerID: string(d.Owner), Name: d.Name,
		Kind: d.Kind, CreatedAt: ms(d.CreatedAt), LastSeenAt: ms(d.LastSeenAt), InstallHash: d.InstallHash}), "create device")
}

func (r *repo) GetTrustedDevice(ctx context.Context, id string) (*access.TrustedDevice, error) {
	d, err := r.q.GetTrustedDevice(ctx, id)
	if err := notFound(err, "device"); err != nil {
		return nil, err
	}
	out := toTrustedDevice(d)
	return &out, nil
}

func (r *repo) ListTrustedDevices(ctx context.Context, owner kernel.OwnerID) ([]access.TrustedDevice, error) {
	rows, err := r.q.ListTrustedDevices(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list devices")
	}
	out := make([]access.TrustedDevice, 0, len(rows))
	for _, d := range rows {
		out = append(out, toTrustedDevice(d))
	}
	return out, nil
}

func (r *repo) TouchTrustedDevice(ctx context.Context, id string, at time.Time) error {
	return wrap(r.q.TouchTrustedDevice(ctx, db.TouchTrustedDeviceParams{ID: id, LastSeenAt: ms(at)}), "touch device")
}

func (r *repo) RemoveTrustedDevice(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error {
	if err := r.RetireTrustedDevice(ctx, owner, id, at); err != nil {
		return err
	}
	return r.EndDeviceSessions(ctx, owner, id, at)
}

func (r *repo) RetireTrustedDevice(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error {
	n, err := r.q.RemoveTrustedDevice(ctx, db.RemoveTrustedDeviceParams{OwnerID: string(owner), ID: id, RemovedAt: nullMS(&at)})
	if err != nil {
		return wrap(err, "remove device")
	}
	if n == 0 {
		return kernel.NotFound("no device %s", id)
	}
	return nil
}

func (r *repo) EndDeviceSessions(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error {
	hashes, err := r.q.DeleteDeviceSessions(ctx, id)
	r.returned(err, len(hashes))
	if err := r.ended(err); err != nil {
		return wrap(err, "sign the device out")
	}
	return r.webSessionsEnded(ctx, owner, at, hashes, id)
}

func (r *repo) openDeviceRequest(d db.DeviceRequest) (*access.DeviceRequest, error) {
	var err error
	d.Code, d.SecretHash, err = r.vault.OpenCode("device_requests", d.ID, d.Code, d.SecretHash)
	if err != nil {
		return nil, err
	}
	return &access.DeviceRequest{ID: d.ID, Code: d.Code, SecretHash: d.SecretHash, Name: d.Name, Status: d.Status,
		Owner: kernel.OwnerID(d.OwnerID), DeviceID: d.DeviceID, CreatedAt: tm(d.CreatedAt), ExpiresAt: tm(d.ExpiresAt),
		InstallHash: d.InstallHash, Kind: d.Kind, Where: d.Location, ApprovedBy: d.ApprovedBy}, nil
}

func (r *repo) CreateDeviceRequest(ctx context.Context, d *access.DeviceRequest) error {
	code, hash := r.vault.SealCode("device_requests", d.ID, d.Code, d.SecretHash)
	err := r.q.CreateDeviceRequest(ctx, db.CreateDeviceRequestParams{ID: d.ID, Code: code, SecretHash: hash,
		Name: d.Name, Status: d.Status, OwnerID: string(d.Owner), DeviceID: d.DeviceID,
		CreatedAt: ms(d.CreatedAt), ExpiresAt: ms(d.ExpiresAt), InstallHash: d.InstallHash, Kind: d.Kind, Location: d.Where,
		ApprovedBy: d.ApprovedBy})
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("another device is waiting with code %s", d.Code).WithFix("ask to connect again")
	}
	return wrap(err, "create device request")
}

func (r *repo) DeviceRequestCodeTaken(ctx context.Context, code string) (bool, error) {
	n, err := r.q.DeviceRequestCodeTaken(ctx, r.vault.CodeTag("device_requests", code))
	return n > 0, wrap(err, "check device code")
}

func (r *repo) CountWaitingDeviceRequests(ctx context.Context, now time.Time) (int, error) {
	n, err := r.q.CountWaitingDeviceRequests(ctx, ms(now))
	return int(n), wrap(err, "count waiting devices")
}

func (r *repo) GetDeviceRequest(ctx context.Context, id string) (*access.DeviceRequest, error) {
	d, err := r.q.GetDeviceRequest(ctx, id)
	if err := notFound(err, "device request"); err != nil {
		return nil, err
	}
	return r.openDeviceRequest(d)
}

func (r *repo) GetPendingDeviceRequestByCode(ctx context.Context, code string) (*access.DeviceRequest, error) {
	d, err := r.q.GetPendingDeviceRequestByCode(ctx, r.vault.CodeTag("device_requests", code))
	if err := notFound(err, "device request"); err != nil {
		return nil, err
	}
	return r.openDeviceRequest(d)
}

func (r *repo) ListPendingDeviceRequests(ctx context.Context, now time.Time) ([]access.DeviceRequest, error) {
	rows, err := r.q.ListPendingDeviceRequests(ctx, ms(now))
	if err != nil {
		return nil, wrap(err, "list device requests")
	}
	return openRows(rows, r.openDeviceRequest)
}

func (r *repo) UpdateDeviceRequest(ctx context.Context, d *access.DeviceRequest, from string) error {
	n, err := r.q.UpdateDeviceRequest(ctx, db.UpdateDeviceRequestParams{ID: d.ID, Status: d.Status, OwnerID: string(d.Owner),
		DeviceID: d.DeviceID, ApprovedBy: d.ApprovedBy, FromStatus: from})
	if err != nil {
		return wrap(err, "update device request")
	}
	if n == 0 {
		return kernel.Conflict("this device request was already answered").WithFix("ask to connect again on the new device")
	}
	return nil
}

func (r *repo) CancelDeviceRequestsFrom(ctx context.Context, installHash string) error {
	return wrap(r.q.CancelDeviceRequestsFrom(ctx, installHash), "replace device requests")
}

func (r *repo) CancelApprovedDeviceRequests(ctx context.Context, owner kernel.OwnerID) error {
	return wrap(r.q.CancelApprovedDeviceRequests(ctx, string(owner)), "cancel approved device requests")
}

func (r *repo) LocalApprover(ctx context.Context, deviceID string) (string, error) {
	by, err := r.q.LocalApprover(ctx, deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return by, wrap(err, "read who approved a device")
}

func (r *repo) TrustedDeviceSignedIn(ctx context.Context, owner kernel.OwnerID, id string, now time.Time) (bool, error) {
	n, err := r.q.TrustedDeviceSignedIn(ctx, db.TrustedDeviceSignedInParams{ID: id, OwnerID: string(owner), Now: ms(now)})
	return n > 0, wrap(err, "check an approved device")
}

func (r *repo) DeleteDeviceRequestsBefore(ctx context.Context, before time.Time) error {
	return wrap(r.q.DeleteDeviceRequestsBefore(ctx, ms(before)), "delete old device requests")
}

func (r *repo) ListDeviceApprovals(ctx context.Context, owner kernel.OwnerID) (map[string][]string, error) {
	rows, err := r.q.ListDeviceApprovals(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list device approvals")
	}
	children := make(map[string][]string)
	for _, row := range rows {
		children[row.ApprovedBy] = append(children[row.ApprovedBy], row.ID)
	}
	return children, nil
}

// Keep the Local link apart from the request. Older servers take any
// approver on the request to mean a Public sign-in. A link has the new
// device ID, not a request ID, and no code or proof to retain.
func (r *repo) RecordLocalApproval(ctx context.Context, d *access.DeviceRequest, by string) error {
	return r.CreateDeviceRequest(ctx, &access.DeviceRequest{ID: d.DeviceID, DeviceID: d.DeviceID, Owner: d.Owner,
		ApprovedBy: by, Status: "linked", CreatedAt: d.CreatedAt, ExpiresAt: d.ExpiresAt})
}
