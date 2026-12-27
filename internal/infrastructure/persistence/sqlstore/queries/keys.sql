-- name: GetKeyHelper :one
SELECT * FROM key_helpers WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id);

-- name: ListKeyHelpers :many
SELECT * FROM key_helpers WHERE owner_id = sqlc.arg(owner_id) ORDER BY created_at, machine_id;

-- name: GetKeyRequest :one
SELECT * FROM key_requests WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: ListKeyRequests :many
SELECT * FROM key_requests WHERE owner_id = sqlc.arg(owner_id) ORDER BY asked_at DESC, id;

-- name: DeleteClosedKeyRequests :exec
DELETE FROM key_requests WHERE state = 'closed' AND closed_at < sqlc.arg(before);

-- A change to a computer's row or to its requests first takes LockRequests
-- (permission.sql) for that computer, then reads the time and the rows.

-- name: SaveKeyHelper :exec
-- Keeps when the row was made.
INSERT INTO key_helpers (owner_id, machine_id, helper_id, verify_key, statement, signature, state, round, warned, approved_by, unanswered,
  retry_at, created_at, changed_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(machine_id), sqlc.arg(helper_id), sqlc.arg(verify_key), sqlc.arg(statement), sqlc.arg(signature),
  sqlc.arg(state), sqlc.arg(round), sqlc.arg(warned), sqlc.arg(approved_by), sqlc.arg(unanswered), sqlc.arg(retry_at),
  sqlc.arg(created_at), sqlc.arg(changed_at))
ON CONFLICT (owner_id, machine_id) DO UPDATE SET helper_id = excluded.helper_id, verify_key = excluded.verify_key,
  statement = excluded.statement, signature = excluded.signature, state = excluded.state, round = excluded.round, warned = excluded.warned,
  approved_by = excluded.approved_by, unanswered = excluded.unanswered, retry_at = excluded.retry_at, changed_at = excluded.changed_at;

-- name: AddKeyRequest :exec
INSERT INTO key_requests (id, owner_id, machine_id, session_id, helper_id, verify_key, request, signature, asked_at, deadline_at, state, warned)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(machine_id), sqlc.arg(session_id), sqlc.arg(helper_id), sqlc.arg(verify_key),
  sqlc.arg(request), sqlc.arg(signature), sqlc.arg(asked_at), sqlc.arg(deadline_at), sqlc.arg(state), sqlc.arg(warned));

-- name: SaveKeyRequest :execrows
-- What was signed never changes, and neither does a request that is closed.
UPDATE key_requests SET state = sqlc.arg(state), result = sqlc.arg(result), warned = sqlc.arg(warned), answered_by = sqlc.arg(answered_by),
  uses = sqlc.arg(uses), status = sqlc.arg(status), last_report_missing = sqlc.arg(last_report_missing), sealed = sqlc.narg(sealed),
  closed_at = sqlc.narg(closed_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND state <> 'closed';

-- name: GetKeyRequestOfHelper :one
-- For the helper's own calls, which name no account. Check its signature with
-- the row's verify_key before anything of the row is used.
SELECT * FROM key_requests WHERE id = sqlc.arg(id);

-- name: ListOpenKeyRequests :many
SELECT * FROM key_requests WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id) AND state <> 'closed'
ORDER BY asked_at, id;

-- name: ListComputersWithOpenKeyRequests :many
SELECT DISTINCT owner_id, machine_id FROM key_requests WHERE state <> 'closed' ORDER BY owner_id, machine_id;

-- name: CloseOpenKeyRequests :execrows
-- Closes every open request of every account: after a restore, and at a start
-- with the switch off. One a helper may have used says that its last report is
-- missing.
UPDATE key_requests SET last_report_missing = (state IN ('live', 'stopping')), state = 'closed', result = sqlc.arg(result), sealed = NULL,
  closed_at = sqlc.arg(closed_at)
WHERE state <> 'closed';
