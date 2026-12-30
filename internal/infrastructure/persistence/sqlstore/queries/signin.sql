-- Signing in: accounts as sign-in sees them, signin_devices, refresh
-- tokens, passkeys, recovery codes, sign-in steps, SSO identities, the
-- security log and the settings.

-- name: SetPendingAccountEmail :execrows
UPDATE accounts SET pending_email = sqlc.arg(email) WHERE id = sqlc.arg(id);

-- name: VerifyAccountEmail :execrows
UPDATE accounts SET email = pending_email, pending_email = ''
WHERE id = sqlc.arg(id) AND pending_email = sqlc.arg(email);

-- name: SigninCreateDevice :exec
INSERT INTO signin_devices (id, owner_id, kind, name, location, method, token_hash, token_expires_at, created_at, last_used_at, expires_at, idle_ms, parent_id, approved_by)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(kind), sqlc.arg(name), sqlc.arg(location), sqlc.arg(method), sqlc.arg(token_hash),
  sqlc.arg(token_expires_at), sqlc.arg(created_at), sqlc.arg(last_used_at), sqlc.arg(expires_at), sqlc.arg(idle_ms), sqlc.arg(parent_id),
  sqlc.arg(approved_by));

-- name: SigninGetDeviceByToken :one
SELECT * FROM signin_devices WHERE token_hash = sqlc.arg(token_hash);

-- name: SigninGetDevice :one
SELECT * FROM signin_devices WHERE id = sqlc.arg(id);

-- name: SigninTouchDevice :exec
UPDATE signin_devices SET last_used_at = sqlc.arg(last_used_at)
WHERE id = sqlc.arg(id) AND ended_at IS NULL;

-- name: SigninRenewDevice :execrows
UPDATE signin_devices SET token_hash = sqlc.arg(token_hash), token_expires_at = sqlc.arg(token_expires_at),
  expires_at = sqlc.arg(expires_at), last_used_at = sqlc.arg(last_used_at)
WHERE id = sqlc.arg(id) AND ended_at IS NULL;

-- name: SigninEndDevice :execrows
UPDATE signin_devices SET ended_at = sqlc.arg(ended_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND ended_at IS NULL;

-- name: SigninEndOtherDevices :many
UPDATE signin_devices SET ended_at = sqlc.arg(ended_at)
WHERE owner_id = sqlc.arg(owner_id) AND id <> sqlc.arg(keep) AND ended_at IS NULL RETURNING id;

-- name: SigninClearDeviceParent :execrows
UPDATE signin_devices SET parent_id = ''
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND parent_id <> '';

-- name: SigninListDevices :many
SELECT * FROM signin_devices
WHERE owner_id = sqlc.arg(owner_id) AND ended_at IS NULL AND expires_at > sqlc.arg(now)
ORDER BY last_used_at DESC;

-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (token_hash, device_id, owner_id, created_at, expires_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(device_id), sqlc.arg(owner_id), sqlc.arg(created_at), sqlc.arg(expires_at));

-- name: GetRefreshToken :one
SELECT * FROM refresh_tokens WHERE token_hash = sqlc.arg(token_hash);

-- name: UseRefreshToken :execrows
UPDATE refresh_tokens SET used_at = sqlc.arg(used_at) WHERE token_hash = sqlc.arg(token_hash) AND used_at IS NULL;

-- name: CreatePasskey :exec
INSERT INTO passkeys (id, owner_id, name, public_key, sign_count, aaguid, transports, backup_eligible, backup_state, created_at, last_used_at)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(name), sqlc.arg(public_key), sqlc.arg(sign_count), sqlc.arg(aaguid),
  sqlc.arg(transports), sqlc.arg(backup_eligible), sqlc.arg(backup_state), sqlc.arg(created_at), sqlc.arg(last_used_at));

-- name: GetPasskey :one
SELECT * FROM passkeys WHERE id = sqlc.arg(id);

-- name: ListPasskeys :many
SELECT * FROM passkeys WHERE owner_id = sqlc.arg(owner_id) ORDER BY created_at;

-- name: UsePasskey :exec
UPDATE passkeys SET sign_count = sqlc.arg(sign_count), backup_state = sqlc.arg(backup_state), last_used_at = sqlc.arg(last_used_at)
WHERE id = sqlc.arg(id);

-- name: DeletePasskey :execrows
DELETE FROM passkeys WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: PasskeySettings :many
-- Keep the reminder even if the account has no passkeys.
SELECT codes.remaining, s.data AS server, p.* FROM (
  SELECT COUNT(*) AS remaining FROM recovery_codes
  WHERE recovery_codes.owner_id = sqlc.arg(owner_id) AND used_at IS NULL AND code_hash NOT LIKE 'v2:%'
) codes LEFT JOIN signin_settings s ON s.id = 1 LEFT JOIN passkeys p ON p.owner_id = sqlc.arg(owner_id)
ORDER BY p.created_at;

-- name: DeleteRecoveryCodes :exec
DELETE FROM recovery_codes WHERE owner_id = sqlc.arg(owner_id);

-- name: CreateRecoveryCode :exec
INSERT INTO recovery_codes (code_hash, owner_id, created_at) VALUES (sqlc.arg(code_hash), sqlc.arg(owner_id), sqlc.arg(created_at));

-- name: UseRecoveryCode :one
UPDATE recovery_codes SET used_at = sqlc.arg(used_at) WHERE code_hash = sqlc.arg(code_hash) AND used_at IS NULL
RETURNING owner_id;

-- name: CreateSigninStep :exec
INSERT INTO signin_steps (id_hash, kind, owner_id, binding_hash, data, created_at, expires_at)
VALUES (sqlc.arg(id_hash), sqlc.arg(kind), sqlc.arg(owner_id), sqlc.arg(binding_hash), sqlc.arg(data), sqlc.arg(created_at), sqlc.arg(expires_at));

-- name: TakeSigninStep :one
DELETE FROM signin_steps WHERE id_hash = sqlc.arg(id_hash) AND kind = sqlc.arg(kind)
RETURNING *;

-- name: DeleteSigninSteps :exec
DELETE FROM signin_steps WHERE kind = sqlc.arg(kind);

-- name: DeleteExpiredSigninSteps :execrows
DELETE FROM signin_steps WHERE expires_at <= sqlc.arg(now);

-- name: GetSSOIdentity :one
SELECT owner_id FROM sso_identities WHERE issuer = sqlc.arg(issuer) AND subject = sqlc.arg(subject);

-- name: ListSSOIssuers :many
SELECT DISTINCT issuer FROM sso_identities WHERE owner_id = sqlc.arg(owner_id) ORDER BY issuer;

-- name: CreateSSOIdentity :exec
INSERT INTO sso_identities (issuer, subject, owner_id, created_at)
VALUES (sqlc.arg(issuer), sqlc.arg(subject), sqlc.arg(owner_id), sqlc.arg(created_at));

-- name: AppendSecurityLog :exec
INSERT INTO security_log (id, owner_id, at, kind, method, device, location, detail)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(at), sqlc.arg(kind), sqlc.arg(method), sqlc.arg(device), sqlc.arg(location), sqlc.arg(detail));

-- name: ListSecurityLog :many
SELECT * FROM security_log WHERE owner_id = sqlc.arg(owner_id) ORDER BY at DESC, id DESC LIMIT CAST(sqlc.arg(max_rows) AS BIGINT);

-- name: GetSigninSettings :one
SELECT data FROM signin_settings WHERE id = 1;

-- name: SaveSigninSettings :exec
INSERT INTO signin_settings (id, data, updated_at) VALUES (1, sqlc.arg(data), sqlc.arg(updated_at))
ON CONFLICT (id) DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at;
