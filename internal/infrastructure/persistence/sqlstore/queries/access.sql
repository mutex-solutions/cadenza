-- name: GetOwner :one
SELECT * FROM owners ORDER BY created_at LIMIT 1;

-- name: CreateOwner :exec
INSERT INTO owners (id, password_hash, created_at, email_setup) VALUES (sqlc.arg(id), sqlc.arg(password_hash), sqlc.arg(created_at), sqlc.arg(email_setup));

-- name: UpdateOwnerPassword :execrows
UPDATE owners SET password_hash = sqlc.arg(password_hash) WHERE id = sqlc.arg(id);

-- name: CreateWebSession :exec
INSERT INTO web_sessions (token_hash, owner_id, created_at, expires_at, device_id)
VALUES (sqlc.arg(token_hash), sqlc.arg(owner_id), sqlc.arg(created_at), sqlc.arg(expires_at), sqlc.arg(device_id));

-- name: GetWebSession :one
SELECT * FROM web_sessions WHERE token_hash = sqlc.arg(token_hash);

-- name: DeleteWebSession :one
DELETE FROM web_sessions WHERE token_hash = sqlc.arg(token_hash) RETURNING owner_id, device_id;

-- name: DeleteOwnerWebSessions :many
DELETE FROM web_sessions WHERE owner_id = sqlc.arg(owner_id) RETURNING token_hash;

-- name: CreateMachine :exec
INSERT INTO machines (id, owner_id, name, key_hash, created_at, last_seen_at, removed_at, approved_by)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(name), sqlc.arg(key_hash), sqlc.arg(created_at), sqlc.arg(last_seen_at), sqlc.narg(removed_at),
  sqlc.arg(approved_by));

-- name: GetMachine :one
SELECT * FROM machines WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: GetMachineByKeyHash :one
SELECT * FROM machines WHERE key_hash = sqlc.arg(key_hash);

-- Machines change one column at a time, and only while not removed: no
-- write puts back a removed_at it read before the machine was removed.

-- name: TouchMachine :exec
UPDATE machines SET last_seen_at = sqlc.arg(last_seen_at)
WHERE id = sqlc.arg(id) AND removed_at IS NULL;

-- name: RenameMachine :execrows
UPDATE machines SET name = sqlc.arg(name)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND removed_at IS NULL;

-- name: SetMachineKey :execrows
UPDATE machines SET key_hash = sqlc.arg(key_hash)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND removed_at IS NULL;

-- name: RemoveMachine :execrows
UPDATE machines SET removed_at = sqlc.arg(removed_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND removed_at IS NULL;

-- name: RevokeMachineSessions :exec
UPDATE agent_sessions SET revoked_at = sqlc.arg(revoked_at)
WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id) AND revoked_at IS NULL;

-- name: ListMachines :many
SELECT m.id, m.owner_id, m.name, m.key_hash, m.created_at, m.last_seen_at, m.removed_at, m.approved_by,
  (SELECT COUNT(*) FROM agent_sessions s WHERE s.machine_id = m.id AND s.revoked_at IS NULL) AS session_count
FROM machines m
WHERE m.owner_id = sqlc.arg(owner_id) AND m.removed_at IS NULL
ORDER BY m.name;

-- name: CreatePairing :exec
INSERT INTO pairings (id, code, secret_hash, hostname, status, owner_id, machine_id, machine_name, private_origin, source,
  created_at, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(code), sqlc.arg(secret_hash), sqlc.arg(hostname), sqlc.arg(status), sqlc.arg(owner_id),
  sqlc.arg(machine_id), sqlc.arg(machine_name), sqlc.arg(private_origin), sqlc.arg(source), sqlc.arg(created_at),
  sqlc.arg(expires_at));

-- name: CountListedPairingsFrom :one
-- The live rows one source has in the waiting list: an exact count, not a window.
SELECT COUNT(*) FROM pairings
WHERE source = sqlc.arg(source) AND status = 'pending' AND expires_at > sqlc.arg(now) AND private_origin = TRUE;

-- name: GetPairing :one
SELECT * FROM pairings WHERE id = sqlc.arg(id);

-- name: CountLivePairings :one
SELECT COUNT(*) FROM pairings WHERE code = sqlc.arg(code) AND expires_at > sqlc.arg(now)
  AND status IN ('pending', 'approved');

-- name: GetPendingPairingByCode :one
SELECT * FROM pairings WHERE code = sqlc.arg(code) AND status = 'pending' ORDER BY expires_at DESC LIMIT 1;

-- name: ListPendingPairings :many
-- Only pairings started from a private or loopback address may appear in the
-- one-click "Waiting on this network" list; public-origin attempts stay out.
SELECT * FROM pairings
WHERE status = 'pending' AND expires_at > sqlc.arg(now) AND private_origin = TRUE
ORDER BY created_at, id
LIMIT 50;

-- name: UpdatePairing :execrows
-- Moves a pairing on from the status it was read with; none if it moved on
-- meanwhile, so two approvals or claims of one pairing can't both win.
UPDATE pairings SET status = sqlc.arg(status), owner_id = sqlc.arg(owner_id), machine_id = sqlc.arg(machine_id),
  machine_name = sqlc.arg(machine_name)
WHERE id = sqlc.arg(id) AND status = sqlc.arg(from_status);

-- name: DeleteOldPairings :execrows
-- An approved pairing waits longer for its machine to fetch the key.
DELETE FROM pairings WHERE (status <> 'approved' AND expires_at < sqlc.arg(before))
  OR (status = 'approved' AND expires_at < sqlc.arg(uncollected_before));

-- name: DeleteUncollectedMachines :exec
-- A machine whose pairing went before it fetched its key can never sign in.
DELETE FROM machines WHERE key_hash LIKE 'unclaimed:%'
  AND NOT EXISTS (SELECT 1 FROM pairings p WHERE p.machine_id = machines.id);

-- name: DeleteMachinesWithoutAccount :execrows
DELETE FROM machines WHERE NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = machines.owner_id);

-- name: DeleteHostKeysWithoutAccount :execrows
DELETE FROM host_keys WHERE NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = host_keys.owner_id);

-- name: GetAgentSessionByExternal :one
SELECT * FROM agent_sessions
WHERE machine_id = sqlc.arg(machine_id) AND agent = sqlc.arg(agent) AND external_id = sqlc.arg(external_id) AND revoked_at IS NULL;

-- name: BeforeNewAgentSession :one
-- The revoked sessions of one agent session id on a machine (a revoke holds
-- for that id until the machine is paired again), and the machine's live ones.
SELECT
  CAST((SELECT COUNT(*) FROM agent_sessions r
    WHERE r.machine_id = sqlc.arg(machine_id) AND r.agent = sqlc.arg(agent) AND r.external_id = sqlc.arg(external_id)
      AND r.revoked_at IS NOT NULL) AS BIGINT) AS revoked,
  CAST((SELECT COUNT(*) FROM agent_sessions l
    WHERE l.machine_id = sqlc.arg(machine_id) AND l.revoked_at IS NULL AND l.last_used_at > sqlc.arg(used_since)) AS BIGINT) AS live;

-- name: GetAgentSessionByKeyHash :one
-- A session with its machine.
SELECT sqlc.embed(s), sqlc.embed(m) FROM agent_sessions s JOIN machines m ON m.owner_id = s.owner_id AND m.id = s.machine_id
WHERE s.key_hash = sqlc.arg(key_hash);

-- name: GetAgentSession :one
SELECT * FROM agent_sessions WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: GetAgentSessionNamed :one
-- A session with the name of its machine, '' when the machine is gone.
SELECT sqlc.embed(s), CAST(COALESCE(m.name, '') AS TEXT) AS machine_name
FROM agent_sessions s LEFT JOIN machines m ON m.owner_id = s.owner_id AND m.id = s.machine_id
WHERE s.owner_id = sqlc.arg(owner_id) AND s.id = sqlc.arg(id);

-- name: CreateAgentSession :exec
INSERT INTO agent_sessions (id, owner_id, machine_id, agent, external_id, cwd, repo, key_hash, created_at, last_used_at, revoked_at)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(machine_id), sqlc.arg(agent), sqlc.arg(external_id), sqlc.arg(cwd),
  sqlc.arg(repo), sqlc.arg(key_hash), sqlc.arg(created_at), sqlc.arg(last_used_at), sqlc.narg(revoked_at));

-- Agent sessions too change only the columns a use case owns, and only
-- while not revoked: no write puts back a revoked_at read before the revoke.

-- name: TouchAgentSession :exec
UPDATE agent_sessions SET last_used_at = sqlc.arg(last_used_at)
WHERE id = sqlc.arg(id) AND revoked_at IS NULL;

-- name: RekeyAgentSession :execrows
-- A new key for a live session; an empty cwd or repo keeps the stored one.
UPDATE agent_sessions SET key_hash = sqlc.arg(key_hash), last_used_at = sqlc.arg(last_used_at),
  cwd = CASE WHEN CAST(sqlc.arg(cwd) AS TEXT) = '' THEN cwd ELSE CAST(sqlc.arg(cwd) AS TEXT) END,
  repo = CASE WHEN CAST(sqlc.arg(repo) AS TEXT) = '' THEN repo ELSE CAST(sqlc.arg(repo) AS TEXT) END
WHERE id = sqlc.arg(id) AND revoked_at IS NULL;

-- name: RevokeAgentSession :execrows
UPDATE agent_sessions SET revoked_at = sqlc.arg(revoked_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND revoked_at IS NULL;

-- name: ListAgentSessions :many
SELECT s.id, s.owner_id, s.machine_id, s.agent, s.external_id, s.cwd, s.repo, s.key_hash, s.created_at, s.last_used_at, s.revoked_at,
  m.name AS machine_name, m.approved_by AS machine_approved_by
FROM agent_sessions s JOIN machines m ON m.id = s.machine_id
WHERE s.owner_id = sqlc.arg(owner_id) AND s.revoked_at IS NULL AND m.removed_at IS NULL
ORDER BY s.last_used_at DESC, s.id LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: ListUnusedAgentSessions :many
-- Sessions last used before a time that no stored row names. A revoked one
-- counts only once its machine is gone: until then its id is refused. The last
-- three tables have no index by session, so each is read once for all.
SELECT s.id FROM agent_sessions s
WHERE s.last_used_at < sqlc.arg(before)
  AND (s.revoked_at IS NULL OR NOT EXISTS (SELECT 1 FROM machines m WHERE m.id = s.machine_id AND m.removed_at IS NULL))
  AND NOT EXISTS (SELECT 1 FROM threads t WHERE t.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM posts p WHERE p.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM questions q WHERE q.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM replies r WHERE r.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM session_cursors c WHERE c.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM artifact_reads a WHERE a.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM grants g WHERE g.owner_id = s.owner_id AND g.subject_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM mutes u WHERE u.owner_id = s.owner_id AND u.scope = 'session' AND u.subject_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM access_requests x WHERE x.machine_id = s.machine_id AND x.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM key_requests k WHERE k.owner_id = s.owner_id AND k.machine_id = s.machine_id AND k.session_id = s.id)
  AND s.id NOT IN (SELECT b.session_id FROM publish_requests b)
  AND s.id NOT IN (SELECT f.session_id FROM file_uploads f)
  AND s.id NOT IN (SELECT w.actor_id FROM trace w WHERE w.actor_kind = 'agent')
ORDER BY s.last_used_at, s.id LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);
