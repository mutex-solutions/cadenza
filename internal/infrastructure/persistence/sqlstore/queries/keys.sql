-- name: GetKeyHelper :one
SELECT * FROM key_helpers WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id);

-- name: ListKeyHelpers :many
SELECT * FROM key_helpers WHERE owner_id = sqlc.arg(owner_id) ORDER BY created_at, machine_id;

-- name: CountRemovedKeyHelpers :one
SELECT COUNT(*) FROM key_removed_helpers WHERE owner_id = sqlc.arg(owner_id) AND verify_key = sqlc.arg(verify_key);

-- name: BarKeyHelper :exec
INSERT INTO key_removed_helpers (owner_id, verify_key, removed_at) VALUES (sqlc.arg(owner_id), sqlc.arg(verify_key), sqlc.arg(removed_at))
ON CONFLICT (owner_id, verify_key) DO NOTHING;

-- name: BarMachineKeyHelper :exec
INSERT INTO key_removed_helpers (owner_id, verify_key, removed_at)
SELECT h.owner_id, h.verify_key, CAST(sqlc.arg(removed_at) AS BIGINT) FROM key_helpers h
WHERE h.owner_id = sqlc.arg(owner_id) AND h.machine_id = sqlc.arg(machine_id) AND h.state <> 'removed'
ON CONFLICT (owner_id, verify_key) DO NOTHING;

-- name: GetKeyRequest :one
SELECT * FROM key_requests WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: ListKeyRequests :many
-- All that are open, and the newest of all.
SELECT q.* FROM key_requests q WHERE q.owner_id = sqlc.arg(owner_id) AND (q.state <> 'closed' OR q.id IN (
  SELECT n.id FROM key_requests n WHERE n.owner_id = sqlc.arg(owner_id) ORDER BY n.asked_at DESC, n.id LIMIT CAST(sqlc.arg(newest) AS BIGINT)))
ORDER BY q.asked_at DESC, q.id;

-- name: ListRunningKeyRequests :many
-- Those with a command that its computer said to run after since, open or not.
SELECT DISTINCT request_id FROM key_runs
WHERE owner_id = sqlc.arg(owner_id) AND result = 'running' AND reported_at > sqlc.arg(since) ORDER BY request_id;

-- name: ListSessionKeyRequests :many
-- What a session's earlier requests mean for its next one: all that are open, and the newest of all.
SELECT q.id, q.name, q.method, q.site, q.state, q.result, q.given_at, q.expires_at, q.closed_at FROM key_requests q
WHERE q.owner_id = sqlc.arg(owner_id) AND q.session_id = sqlc.arg(session_id) AND (q.state <> 'closed' OR q.id IN (
  SELECT n.id FROM key_requests n WHERE n.owner_id = sqlc.arg(owner_id) AND n.session_id = sqlc.arg(session_id)
  ORDER BY n.asked_at DESC, n.id LIMIT 200))
ORDER BY q.asked_at DESC, q.id;

-- name: ListKeyRequestsSince :many
-- What a computer's earlier requests mean for its next one.
SELECT id, name, method, site, state, result, given_at, expires_at, closed_at FROM key_requests
WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id) AND (asked_at > sqlc.arg(since) OR state <> 'closed')
ORDER BY asked_at DESC, id LIMIT 200;

-- name: DeleteClosedKeyRequests :exec
DELETE FROM key_requests WHERE state = 'closed' AND closed_at < sqlc.arg(before);

-- A change to a computer's row or to its requests first takes LockRequests
-- (permission.sql) for that computer, then reads the time and the rows.

-- name: SaveKeyHelper :exec
-- Keeps when the row was made.
INSERT INTO key_helpers (owner_id, machine_id, helper_id, verify_key, statement, signature, state, round, approved_by,
  created_at, changed_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(machine_id), sqlc.arg(helper_id), sqlc.arg(verify_key), sqlc.arg(statement), sqlc.arg(signature),
  sqlc.arg(state), sqlc.arg(round), sqlc.arg(approved_by), sqlc.arg(created_at), sqlc.arg(changed_at))
ON CONFLICT (owner_id, machine_id) DO UPDATE SET helper_id = excluded.helper_id, verify_key = excluded.verify_key,
  statement = excluded.statement, signature = excluded.signature, state = excluded.state, round = excluded.round,
  approved_by = excluded.approved_by, changed_at = excluded.changed_at;

-- name: AddKeyRequest :exec
INSERT INTO key_requests (id, owner_id, machine_id, session_id, helper_id, verify_key, request, signature, asked_at, deadline_at, state, name, method, site, fields, submit, polled_at)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(machine_id), sqlc.arg(session_id), sqlc.arg(helper_id), sqlc.arg(verify_key),
  sqlc.arg(request), sqlc.arg(signature), sqlc.arg(asked_at), sqlc.arg(deadline_at), sqlc.arg(state), sqlc.arg(name),
  sqlc.arg(method), sqlc.arg(site), sqlc.arg(fields), sqlc.arg(submit), sqlc.arg(polled_at));

-- name: SaveKeyRequest :execrows
-- What was signed never changes, and neither does a request that is closed, but that its one use may still be stopped.
UPDATE key_requests SET state = sqlc.arg(state), result = sqlc.arg(result), answered_by = sqlc.arg(answered_by), sealed = sqlc.narg(sealed),
  duration = sqlc.arg(duration), expires_at = sqlc.arg(expires_at), given_at = sqlc.arg(given_at),
  picked_at = sqlc.arg(picked_at), polled_at = sqlc.arg(polled_at), closed_at = sqlc.narg(closed_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id)
  AND (state <> 'closed' OR (result = 'consumed' AND sqlc.arg(state) = 'closed' AND sqlc.arg(result) = 'stopped'));

-- name: GetKeyRequestOfHelper :one
-- For the helper's own calls, which name no account. Check its signature with
-- the row's verify_key before anything of the row is used.
SELECT * FROM key_requests WHERE id = sqlc.arg(id);

-- name: ListOpenKeyRequests :many
SELECT * FROM key_requests WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id) AND state <> 'closed'
ORDER BY asked_at, id;

-- name: ListOwnComputersWithOpenKeyRequests :many
SELECT DISTINCT machine_id FROM key_requests WHERE owner_id = sqlc.arg(owner_id) AND state <> 'closed' ORDER BY machine_id;

-- name: EndSessionKeyRequests :exec
-- A session that was revoked asks no more and starts nothing more.
UPDATE key_requests SET result = CASE WHEN state = 'waiting' THEN 'ended' ELSE 'stopped' END, state = 'closed', sealed = NULL,
  closed_at = sqlc.arg(closed_at)
WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND state <> 'closed';

-- name: EndMachineKeyRequests :exec
-- Likewise for a computer that was removed.
UPDATE key_requests SET result = CASE WHEN state = 'waiting' THEN 'ended' ELSE 'stopped' END, state = 'closed', sealed = NULL,
  closed_at = sqlc.arg(closed_at)
WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id) AND state <> 'closed';

-- name: RemoveMachineKeyHelper :exec
UPDATE key_helpers SET state = 'removed', round = round + 1, approved_by = '[]', changed_at = sqlc.arg(changed_at)
WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id) AND state <> 'removed';

-- name: ListComputersWithOpenKeyRequests :many
SELECT DISTINCT owner_id, machine_id FROM key_requests WHERE state <> 'closed' ORDER BY owner_id, machine_id;

-- name: CloseOpenKeyRequests :execrows
-- Closes every open request of every account: after a restore, and at a start
-- with the switch off.
UPDATE key_requests SET state = 'closed', result = sqlc.arg(result), sealed = NULL,
  closed_at = sqlc.arg(closed_at)
WHERE state <> 'closed';

-- name: AddKeyRun :exec
INSERT INTO key_runs(owner_id,request_id,attempt,kind,command,authorized_at)
VALUES (sqlc.arg(owner_id),sqlc.arg(request_id),sqlc.arg(attempt),sqlc.arg(kind),sqlc.arg(command),sqlc.arg(authorized_at));

-- name: GetKeyRun :one
SELECT * FROM key_runs WHERE owner_id = sqlc.arg(owner_id) AND request_id = sqlc.arg(request_id) AND attempt = sqlc.arg(attempt);

-- name: LastKeyRun :one
SELECT CAST(COALESCE(MAX(attempt), 0) AS BIGINT) AS attempt, CAST(COUNT(*) AS BIGINT) AS total FROM key_runs WHERE owner_id = sqlc.arg(owner_id) AND request_id = sqlc.arg(request_id);

-- name: FirstKeyRuns :many
-- Those that keep their time, result and command.
SELECT attempt, kind FROM key_runs WHERE owner_id = sqlc.arg(owner_id) AND request_id = sqlc.arg(request_id) ORDER BY attempt LIMIT CAST(sqlc.arg(kept) AS BIGINT);

-- name: SaveKeyReport :execrows
UPDATE key_runs SET reported_at = sqlc.arg(reported_at), launched = sqlc.arg(launched), result = sqlc.arg(result), code = sqlc.arg(code),
  reason = sqlc.arg(reason), page = sqlc.arg(page), submitted = sqlc.arg(submitted)
WHERE owner_id = sqlc.arg(owner_id) AND request_id = sqlc.arg(request_id) AND attempt = sqlc.arg(attempt);
