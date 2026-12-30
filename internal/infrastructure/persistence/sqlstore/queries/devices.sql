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

-- name: DeleteDeviceSessions :many
DELETE FROM web_sessions WHERE device_id = sqlc.arg(device_id) RETURNING token_hash;

-- name: CreateDeviceRequest :exec
INSERT INTO device_requests (id, code, secret_hash, name, status, owner_id, device_id, created_at, expires_at,
  install_hash, kind, location, approved_by)
VALUES (sqlc.arg(id), sqlc.arg(code), sqlc.arg(secret_hash), sqlc.arg(name), sqlc.arg(status), sqlc.arg(owner_id),
  sqlc.arg(device_id), sqlc.arg(created_at), sqlc.arg(expires_at), sqlc.arg(install_hash), sqlc.arg(kind),
  sqlc.arg(location), sqlc.arg(approved_by));

-- name: GetDeviceRequest :one
SELECT * FROM device_requests WHERE id = sqlc.arg(id) AND status <> 'linked';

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

-- name: LocalApprover :one
-- A link has the id of the device that was approved.
SELECT approved_by FROM device_requests WHERE id = sqlc.arg(id) AND status = 'linked';

-- name: TrustedDeviceSignedIn :one
SELECT COUNT(*) FROM trusted_devices d JOIN web_sessions w ON w.device_id = d.id
WHERE d.id = sqlc.arg(id) AND d.owner_id = sqlc.arg(owner_id) AND d.removed_at IS NULL
  AND w.owner_id = d.owner_id AND w.expires_at > sqlc.arg(now);

-- name: DeleteDeviceRequestsBefore :exec
-- A device that removed itself can still connect two approvals.
DELETE FROM device_requests WHERE device_requests.expires_at < sqlc.arg(before)
  AND (device_requests.status <> 'linked' OR (
    NOT EXISTS (SELECT 1 FROM trusted_devices d WHERE d.id = device_requests.device_id AND d.removed_at IS NULL)
    AND device_requests.device_id NOT IN (SELECT l.approved_by FROM device_requests l WHERE l.status = 'linked')));

-- name: ListDeviceApprovals :many
-- Include a device that signed itself out: it may have approved another. An
-- app hangs on the browser it was signed in from, or on the Local device whose
-- web session that was.
SELECT s.id, s.approved_by FROM signin_devices s WHERE s.owner_id = sqlc.arg(owner_id) AND s.approved_by <> ''
UNION ALL
SELECT s.id, s.parent_id FROM signin_devices s WHERE s.owner_id = sqlc.arg(owner_id) AND s.parent_id <> ''
UNION ALL
SELECT s.id, w.device_id FROM signin_devices s JOIN web_sessions w ON w.token_hash = SUBSTR(s.parent_id, 4)
WHERE s.owner_id = sqlc.arg(owner_id) AND s.parent_id LIKE 'ws:%' AND w.owner_id = s.owner_id
UNION ALL
SELECT d.id, r.approved_by FROM trusted_devices d JOIN device_requests r ON r.device_id = d.id
WHERE d.owner_id = sqlc.arg(owner_id) AND r.owner_id = d.owner_id
  AND r.status = 'linked' AND r.approved_by <> '';
