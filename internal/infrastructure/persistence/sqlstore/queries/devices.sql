-- name: CreateTrustedDevice :exec
INSERT INTO trusted_devices (id, owner_id, name, kind, created_at, last_seen_at, removed_at, install_hash)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(name), sqlc.arg(kind), sqlc.arg(created_at), sqlc.arg(last_seen_at), NULL,
  sqlc.arg(install_hash));

-- name: GetTrustedDevice :one
SELECT * FROM trusted_devices WHERE id = sqlc.arg(id);

-- name: ListTrustedDevices :many
SELECT * FROM trusted_devices WHERE owner_id = sqlc.arg(owner_id) AND removed_at IS NULL ORDER BY created_at, id;

-- name: TouchTrustedDevice :exec
-- Only while the device isn't removed, so a touch can't undo a removal.
UPDATE trusted_devices SET last_seen_at = sqlc.arg(last_seen_at) WHERE id = sqlc.arg(id) AND removed_at IS NULL;

-- name: RemoveTrustedDevice :execrows
UPDATE trusted_devices SET removed_at = sqlc.arg(removed_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND removed_at IS NULL;

-- name: DeleteDeviceSessions :exec
DELETE FROM web_sessions WHERE device_id = sqlc.arg(device_id);

-- name: CreateDeviceRequest :exec
INSERT INTO device_requests (id, code, secret_hash, name, status, owner_id, device_id, created_at, expires_at,
  install_hash, kind, location, approved_by)
VALUES (sqlc.arg(id), sqlc.arg(code), sqlc.arg(secret_hash), sqlc.arg(name), sqlc.arg(status), sqlc.arg(owner_id),
  sqlc.arg(device_id), sqlc.arg(created_at), sqlc.arg(expires_at), sqlc.arg(install_hash), sqlc.arg(kind),
  sqlc.arg(location), sqlc.arg(approved_by));

-- name: GetDeviceRequest :one
SELECT * FROM device_requests WHERE id = sqlc.arg(id);

-- name: GetPendingDeviceRequestByCode :one
SELECT * FROM device_requests WHERE code = sqlc.arg(code) AND status = 'pending' ORDER BY created_at DESC LIMIT 1;

-- name: DeviceRequestCodeTaken :one
-- A code is live while its request can still be approved or collected.
SELECT COUNT(*) FROM device_requests WHERE code = sqlc.arg(code) AND status IN ('pending', 'approved');

-- name: CountWaitingDeviceRequests :one
SELECT COUNT(*) FROM device_requests WHERE status = 'pending' AND expires_at > sqlc.arg(now);

-- name: ListPendingDeviceRequests :many
SELECT * FROM device_requests WHERE status = 'pending' AND expires_at > sqlc.arg(now) ORDER BY created_at, id;

-- name: UpdateDeviceRequest :execrows
-- Moves a request on from the status it was read with; none if it moved on
-- meanwhile, so an approval and a denial (or two claims) can't both win.
UPDATE device_requests SET status = sqlc.arg(status), owner_id = sqlc.arg(owner_id), device_id = sqlc.arg(device_id),
  approved_by = sqlc.arg(approved_by)
WHERE id = sqlc.arg(id) AND status = sqlc.arg(from_status);

-- name: CancelDeviceRequestsFrom :exec
-- The requests one install still has open, approved or not: its new request
-- replaces them.
UPDATE device_requests SET status = 'cancelled'
WHERE install_hash = sqlc.arg(install_hash) AND status IN ('pending', 'approved');

-- name: CancelApprovedDeviceRequests :exec
-- The requests an owner approved that no device has collected yet.
UPDATE device_requests SET status = 'cancelled' WHERE owner_id = sqlc.arg(owner_id) AND status = 'approved';

-- name: DeleteDeviceRequestsBefore :exec
DELETE FROM device_requests WHERE expires_at < sqlc.arg(before);
