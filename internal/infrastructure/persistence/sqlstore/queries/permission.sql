-- name: PolicyRows :many
-- Everything that decides one agent session's reads and edits, in one round
-- trip: the level (kind 'level', in num, with what agents may edit in rule),
-- the owner's settings ('setting': rule, machine in subject, hidden in num),
-- the grants naming the session or its machine ('grant': scope in rule,
-- editing in can_edit) and the artifacts the owner refused the session to
-- edit ('refused').
SELECT CAST('level' AS TEXT) AS kind, CAST('' AS TEXT) AS artifact_id, CAST('' AS TEXT) AS id, CAST(agents_edit AS TEXT) AS rule,
  CAST('' AS TEXT) AS subject, CAST('' AS TEXT) AS origin, CAST('' AS TEXT) AS request_id, level AS num,
  CAST(0 AS BIGINT) AS can_edit
FROM access_levels WHERE access_levels.owner_id = sqlc.arg(owner_id)
UNION ALL
SELECT 'setting', s.artifact_id, '', s.rule, s.machine_id, '', '', s.hidden, 0
FROM artifact_access s
WHERE s.owner_id = sqlc.arg(owner_id) AND s.artifact_id = sqlc.arg(artifact_id)
UNION ALL
SELECT 'grant', g.artifact_id, g.id, g.scope, g.subject_id, g.origin, g.request_id, g.created_at,
  CASE WHEN g.can_edit THEN 1 ELSE 0 END
FROM grants g
WHERE g.owner_id = sqlc.arg(owner_id) AND g.artifact_id = sqlc.arg(artifact_id)
  AND ((g.scope = 'session' AND g.subject_id = sqlc.arg(session_id)) OR (g.scope = 'machine' AND g.subject_id = sqlc.arg(machine_id)))
UNION ALL
SELECT 'refused', x.artifact_id, '', '', x.session_id, '', '', 0, 0
FROM access_requests x
WHERE x.owner_id = sqlc.arg(owner_id) AND x.artifact_id = sqlc.arg(artifact_id)
  AND x.session_id = sqlc.arg(session_id) AND x.status = 'denied' AND x.wants = 'edit';

-- name: AllPolicyRows :many
-- The same policy for the whole library.
SELECT CAST('level' AS TEXT) AS kind, CAST('' AS TEXT) AS artifact_id, CAST('' AS TEXT) AS id, CAST(agents_edit AS TEXT) AS rule,
  CAST('' AS TEXT) AS subject, CAST('' AS TEXT) AS origin, CAST('' AS TEXT) AS request_id, level AS num,
  CAST(0 AS BIGINT) AS can_edit
FROM access_levels WHERE access_levels.owner_id = sqlc.arg(owner_id)
UNION ALL
SELECT 'setting', s.artifact_id, '', s.rule, s.machine_id, '', '', s.hidden, 0
FROM artifact_access s
WHERE s.owner_id = sqlc.arg(owner_id)
UNION ALL
SELECT 'grant', g.artifact_id, g.id, g.scope, g.subject_id, g.origin, g.request_id, g.created_at,
  CASE WHEN g.can_edit THEN 1 ELSE 0 END
FROM grants g
WHERE g.owner_id = sqlc.arg(owner_id)
  AND ((g.scope = 'session' AND g.subject_id = sqlc.arg(session_id)) OR (g.scope = 'machine' AND g.subject_id = sqlc.arg(machine_id)))
UNION ALL
SELECT 'refused', x.artifact_id, '', '', x.session_id, '', '', 0, 0
FROM access_requests x
WHERE x.owner_id = sqlc.arg(owner_id)
  AND x.session_id = sqlc.arg(session_id) AND x.status = 'denied' AND x.wants = 'edit';

-- name: ListEditRefusals :many
-- The sessions the owner refused to edit one artifact.
SELECT DISTINCT session_id FROM access_requests
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND status = 'denied' AND wants = 'edit';

-- name: GetAccessChoices :one
-- The level and what agents may edit, which the owner's screens read together.
SELECT level, agents_edit FROM access_levels WHERE owner_id = sqlc.arg(owner_id);

-- name: SetAgentsEdit :exec
-- An account that never chose a level gets the default one with its row.
INSERT INTO access_levels (owner_id, level, agents_edit, updated_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(level), sqlc.arg(agents_edit), sqlc.arg(updated_at))
ON CONFLICT (owner_id) DO UPDATE SET agents_edit = excluded.agents_edit, updated_at = excluded.updated_at;

-- name: GetLevel :one
SELECT level FROM access_levels WHERE owner_id = sqlc.arg(owner_id);

-- name: SetLevel :exec
INSERT INTO access_levels (owner_id, level, updated_at) VALUES (sqlc.arg(owner_id), sqlc.arg(level), sqlc.arg(updated_at))
ON CONFLICT (owner_id) DO UPDATE SET level = excluded.level, updated_at = excluded.updated_at;

-- name: GetArtifactAccess :one
SELECT * FROM artifact_access WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: SaveArtifactAccess :exec
INSERT INTO artifact_access (owner_id, artifact_id, rule, machine_id, hidden, updated_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(rule), sqlc.arg(machine_id), sqlc.arg(hidden), sqlc.arg(updated_at))
ON CONFLICT (owner_id, artifact_id) DO UPDATE SET rule = excluded.rule, machine_id = excluded.machine_id,
  hidden = excluded.hidden, updated_at = excluded.updated_at;

-- name: DeleteArtifactAccess :exec
DELETE FROM artifact_access WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: CreateGrant :execrows
INSERT INTO grants (id, owner_id, artifact_id, scope, subject_id, origin, request_id, created_at, reply_id, can_edit)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(scope), sqlc.arg(subject_id), sqlc.arg(origin),
  sqlc.arg(request_id), sqlc.arg(created_at), sqlc.arg(reply_id), sqlc.arg(can_edit))
ON CONFLICT (owner_id, artifact_id, scope, subject_id) DO NOTHING;

-- name: GetGrant :one
SELECT * FROM grants WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: GrantBySubject :one
SELECT * FROM grants
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id)
  AND scope = sqlc.arg(scope) AND subject_id = sqlc.arg(subject_id);

-- name: SetGrantEdit :execrows
-- Only a session's grant can give editing.
UPDATE grants SET can_edit = sqlc.arg(can_edit)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND scope = 'session';

-- name: DeleteGrant :exec
DELETE FROM grants WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: ListGrants :many
SELECT * FROM grants
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id)
ORDER BY created_at, id;

-- name: ListAllGrants :many
SELECT * FROM grants WHERE owner_id = sqlc.arg(owner_id)
ORDER BY created_at, id;

-- name: LinkReplyGrant :exec
INSERT INTO reply_grants (owner_id, reply_id, grant_id)
VALUES (sqlc.arg(owner_id), sqlc.arg(reply_id), sqlc.arg(grant_id))
ON CONFLICT (owner_id, reply_id, grant_id) DO NOTHING;

-- name: ReplyGrantsFor :many
SELECT g.id, g.owner_id, g.artifact_id, g.scope, g.subject_id, g.origin, g.request_id, g.created_at, g.reply_id, g.can_edit
FROM reply_grants rg
JOIN grants g ON g.owner_id = rg.owner_id AND g.id = rg.grant_id
WHERE rg.owner_id = sqlc.arg(owner_id) AND rg.reply_id = sqlc.arg(reply_id)
ORDER BY g.created_at, g.id;

-- name: DeleteReplyGrantLinks :exec
DELETE FROM reply_grants WHERE owner_id = sqlc.arg(owner_id) AND reply_id = sqlc.arg(reply_id);

-- name: GrantReplyLinkCount :one
SELECT CAST(COUNT(*) AS BIGINT) FROM reply_grants
WHERE owner_id = sqlc.arg(owner_id) AND grant_id = sqlc.arg(grant_id);

-- name: DeleteGrantReplyLinks :exec
DELETE FROM reply_grants WHERE owner_id = sqlc.arg(owner_id) AND grant_id = sqlc.arg(grant_id);

-- name: CreateAccessRequest :exec
INSERT INTO access_requests (id, owner_id, artifact_id, session_id, machine_id, reason, status, created_at, expires_at, decided_at, wants)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(session_id), sqlc.arg(machine_id), sqlc.arg(reason),
  sqlc.arg(status), sqlc.arg(created_at), sqlc.arg(expires_at), sqlc.narg(decided_at), sqlc.arg(wants));

-- name: LockRequests :exec
-- Takes the machine's request lock until the transaction ends: a write to
-- one row, which both engines hold until commit.
INSERT INTO request_locks (owner_id, machine_id) VALUES (sqlc.arg(owner_id), sqlc.arg(machine_id))
ON CONFLICT (owner_id, machine_id) DO UPDATE SET machine_id = excluded.machine_id;

-- name: LockSessionRequests :exec
-- LockRequests for the machine of a session: revoking takes it, so a request
-- racing the revoke either sees the session revoked or is closed by it.
INSERT INTO request_locks (owner_id, machine_id)
SELECT s.owner_id, s.machine_id FROM agent_sessions s WHERE s.owner_id = sqlc.arg(owner_id) AND s.id = sqlc.arg(session_id)
ON CONFLICT (owner_id, machine_id) DO UPDATE SET machine_id = excluded.machine_id;

-- name: LockMachineRequests :exec
-- LockRequests for a machine that exists, so an id that names none stores
-- no lock row: granting to a machine checks it under this lock, and
-- removing the machine takes it too.
INSERT INTO request_locks (owner_id, machine_id)
SELECT m.owner_id, m.id FROM machines m WHERE m.owner_id = sqlc.arg(owner_id) AND m.id = sqlc.arg(machine_id)
ON CONFLICT (owner_id, machine_id) DO UPDATE SET machine_id = excluded.machine_id;

-- name: CountLiveMachines :one
SELECT CAST(COUNT(*) AS BIGINT) FROM machines
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(machine_id) AND removed_at IS NULL;

-- name: CountLiveSessions :one
-- A live session isn't revoked and its machine isn't removed.
SELECT CAST(COUNT(*) AS BIGINT) FROM agent_sessions s JOIN machines m ON m.owner_id = s.owner_id AND m.id = s.machine_id
WHERE s.owner_id = sqlc.arg(owner_id) AND s.id = sqlc.arg(session_id) AND s.revoked_at IS NULL AND m.removed_at IS NULL;

-- name: LiveSessionMachine :one
-- The machine of a live session used after a moment (see CountLiveSessions).
SELECT s.machine_id FROM agent_sessions s JOIN machines m ON m.owner_id = s.owner_id AND m.id = s.machine_id
WHERE s.owner_id = sqlc.arg(owner_id) AND s.id = sqlc.arg(session_id) AND s.revoked_at IS NULL AND m.removed_at IS NULL
  AND s.last_used_at > sqlc.arg(since);

-- name: ListLiveSessions :many
-- The live sessions used since a moment, the latest first.
SELECT s.id, s.machine_id, s.agent, s.last_used_at, m.name AS machine_name
FROM agent_sessions s JOIN machines m ON m.owner_id = s.owner_id AND m.id = s.machine_id
WHERE s.owner_id = sqlc.arg(owner_id) AND s.revoked_at IS NULL AND m.removed_at IS NULL AND s.last_used_at >= sqlc.arg(since)
ORDER BY s.last_used_at DESC, s.id;

-- name: GetAccessRequest :one
SELECT * FROM access_requests WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: UpdateAccessRequest :execrows
-- Every change of a request closes an open one: none if it closed meanwhile,
-- so an allow and a deny at once, or an allow racing a revoke, can't both win.
UPDATE access_requests SET status = sqlc.arg(status), decided_at = sqlc.narg(decided_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND status = 'open';

-- name: ReopenAccessRequest :execrows
-- Undo puts an answered request back as it was, if nothing changed it since.
UPDATE access_requests SET status = 'open', decided_at = NULL
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND status = sqlc.arg(status);

-- name: OpenAccessRequest :one
SELECT * FROM access_requests
WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND artifact_id = sqlc.arg(artifact_id) AND status = 'open';

-- name: DeniedAccessRequest :one
-- The session's latest request for the artifact that the owner said no to. A
-- no to editing whose time is over (ForgetDeniedRequests) answers a request to
-- edit only.
SELECT * FROM access_requests
WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND artifact_id = sqlc.arg(artifact_id) AND status = 'denied'
  AND (wants <> 'edit' OR CAST(sqlc.arg(wants) AS TEXT) = 'edit' OR expires_at > decided_at)
ORDER BY decided_at DESC, id
LIMIT 1;

-- name: ForgetDeniedRequests :exec
-- A no stands until the owner changes access, for one artifact or (with an
-- empty artifact_id) for all: the sessions told no may then ask to read again.
-- A no to editing goes on refusing that; its time ends, so that it no longer
-- answers a request to read.
UPDATE access_requests SET status = CASE WHEN wants = 'edit' THEN status ELSE 'expired' END,
  expires_at = CASE WHEN wants = 'edit' THEN COALESCE(decided_at, created_at) ELSE expires_at END
WHERE owner_id = sqlc.arg(owner_id) AND status = 'denied'
  AND (artifact_id = sqlc.arg(artifact_id) OR CAST(sqlc.arg(artifact_id) AS TEXT) = '');

-- name: SetAccessRequestReason :exec
-- A repeat's reason, and what it asks for when that is more than before.
UPDATE access_requests SET reason = sqlc.arg(reason), wants = sqlc.arg(wants)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND status = 'open';

-- name: CountOpenAccessRequests :one
SELECT
  CAST(COALESCE(SUM(CASE WHEN session_id = sqlc.arg(session_id) THEN 1 ELSE 0 END), 0) AS BIGINT) AS for_session,
  CAST(COUNT(*) AS BIGINT) AS for_machine
FROM access_requests
WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id) AND status = 'open' AND expires_at > sqlc.arg(now);

-- name: ListOpenAccessRequests :many
SELECT r.id, r.owner_id, r.artifact_id, r.session_id, r.machine_id, r.reason, r.status, r.created_at, r.expires_at, r.decided_at, r.wants,
  CAST(COALESCE((SELECT MAX(d.decided_at) FROM access_requests d
    WHERE d.owner_id = r.owner_id AND d.artifact_id = r.artifact_id AND d.machine_id = r.machine_id AND d.status = 'denied'), 0) AS BIGINT) AS denied_at
FROM access_requests r
WHERE r.owner_id = sqlc.arg(owner_id) AND r.status = 'open' AND r.expires_at > sqlc.arg(now)
ORDER BY r.created_at, r.id
LIMIT 500;

-- name: CreateMute :exec
INSERT INTO mutes (id, owner_id, scope, subject_id, created_at)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(scope), sqlc.arg(subject_id), sqlc.arg(created_at))
ON CONFLICT (owner_id, scope, subject_id) DO NOTHING;

-- name: GetMute :one
SELECT * FROM mutes WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: DeleteMute :exec
DELETE FROM mutes WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: ListMutes :many
SELECT * FROM mutes WHERE owner_id = sqlc.arg(owner_id) ORDER BY created_at, id;

-- name: CountMutes :one
SELECT CAST(COUNT(*) AS BIGINT) FROM mutes
WHERE owner_id = sqlc.arg(owner_id)
  AND ((scope = 'session' AND subject_id = sqlc.arg(session_id)) OR (scope = 'machine' AND subject_id = sqlc.arg(machine_id)));

-- name: AddArtifactFile :exec
INSERT INTO artifact_files (owner_id, sha256, thread_id) VALUES (sqlc.arg(owner_id), sqlc.arg(sha256), sqlc.arg(thread_id))
ON CONFLICT (owner_id, sha256, thread_id) DO NOTHING;

-- name: ThreadsWithFile :many
-- The threads a stored file belongs to, as the permission check needs them:
-- a page of them after a thread id ('' for the first page).
SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.author, t.unpublished
FROM artifact_files f JOIN threads t ON t.id = f.thread_id AND t.owner_id = f.owner_id
WHERE f.owner_id = sqlc.arg(owner_id) AND f.sha256 = sqlc.arg(sha256) AND f.thread_id > sqlc.arg(after)
ORDER BY f.thread_id
LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: SessionGrants :many
SELECT id, artifact_id FROM grants
WHERE owner_id = sqlc.arg(owner_id) AND scope = 'session' AND subject_id = sqlc.arg(session_id);

-- name: DeleteSessionGrants :exec
DELETE FROM grants WHERE owner_id = sqlc.arg(owner_id) AND scope = 'session' AND subject_id = sqlc.arg(session_id);

-- name: SessionOpenRequests :many
SELECT id, artifact_id FROM access_requests
WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND status = 'open';

-- name: CloseSessionRequests :exec
UPDATE access_requests SET status = 'expired'
WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND status = 'open';

-- name: MachineArtifacts :many
-- The artifacts whose rows change when a machine is removed. Removal locks
-- them, in this order, before it changes anything of theirs.
SELECT t.id FROM threads t
WHERE t.owner_id = sqlc.arg(owner_id) AND t.id IN (
  SELECT q.thread_id FROM questions q JOIN agent_sessions s ON s.owner_id = q.owner_id AND s.id = q.session_id
  WHERE q.owner_id = sqlc.arg(owner_id) AND q.status = 'open' AND s.machine_id = sqlc.arg(machine_id)
  UNION SELECT g.artifact_id FROM grants g
  WHERE g.owner_id = sqlc.arg(owner_id) AND ((g.scope = 'machine' AND g.subject_id = sqlc.arg(machine_id))
    OR (g.scope = 'session' AND g.subject_id IN
      (SELECT s.id FROM agent_sessions s WHERE s.owner_id = sqlc.arg(owner_id) AND s.machine_id = sqlc.arg(machine_id))))
  UNION SELECT r.artifact_id FROM access_requests r
  WHERE r.owner_id = sqlc.arg(owner_id) AND r.machine_id = sqlc.arg(machine_id) AND r.status = 'open'
  UNION SELECT p.artifact_id FROM publish_requests p
  WHERE p.owner_id = sqlc.arg(owner_id) AND p.machine_id = sqlc.arg(machine_id) AND p.status = 'open'
  UNION SELECT a.artifact_id FROM artifact_access a
  WHERE a.owner_id = sqlc.arg(owner_id) AND a.rule = 'machine' AND a.machine_id = sqlc.arg(machine_id))
ORDER BY t.id;

-- name: MachineGrants :many
-- The grants that end with a machine: its own and its sessions'.
SELECT g.id, g.artifact_id, g.scope, g.subject_id FROM grants g
WHERE g.owner_id = sqlc.arg(owner_id) AND ((g.scope = 'machine' AND g.subject_id = sqlc.arg(machine_id))
  OR (g.scope = 'session' AND g.subject_id IN
    (SELECT s.id FROM agent_sessions s WHERE s.owner_id = sqlc.arg(owner_id) AND s.machine_id = sqlc.arg(machine_id))));

-- name: DeleteMachineGrants :exec
DELETE FROM grants
WHERE grants.owner_id = sqlc.arg(owner_id) AND ((grants.scope = 'machine' AND grants.subject_id = sqlc.arg(machine_id))
  OR (grants.scope = 'session' AND grants.subject_id IN
    (SELECT s.id FROM agent_sessions s WHERE s.owner_id = sqlc.arg(owner_id) AND s.machine_id = sqlc.arg(machine_id))));

-- MachineRules lists artifact rules naming a machine that is removed next.
-- name: MachineRules :many
SELECT artifact_id FROM artifact_access
WHERE owner_id = sqlc.arg(owner_id) AND rule = 'machine' AND machine_id = sqlc.arg(machine_id)
ORDER BY artifact_id;

-- CloseMachineRules makes rules naming a removed machine owner-only. The rule
-- covered no other machine, and resetting it to follow the level would widen
-- access to every agent the level allows. Hidden is kept: it is the owner's
-- separate choice.
-- name: CloseMachineRules :exec
UPDATE artifact_access SET rule = 'owner', machine_id = ''
WHERE owner_id = sqlc.arg(owner_id) AND rule = 'machine' AND machine_id = sqlc.arg(machine_id);

-- name: MachineOpenRequests :many
SELECT id, artifact_id, session_id FROM access_requests
WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id) AND status = 'open';

-- name: CloseMachineRequests :exec
UPDATE access_requests SET status = 'expired'
WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id) AND status = 'open';

-- name: CloseMachineQuestions :many
-- The open questions a machine's sessions asked, closed as dismissed: only a
-- session of the same machine could have picked up the answer.
UPDATE questions SET status = 'dismissed', closed_at = sqlc.narg(closed_at)
WHERE questions.owner_id = sqlc.arg(owner_id) AND questions.status = 'open' AND questions.session_id IN
  (SELECT s.id FROM agent_sessions s WHERE s.owner_id = sqlc.arg(owner_id) AND s.machine_id = sqlc.arg(machine_id))
RETURNING id, thread_id, session_id, ordinal;

-- name: CloseMachinePublishRequests :many
-- Expired, not denied: a no would also refuse other agents who ask for the
-- same. One the owner allowed already ('publishing') is left to finish.
UPDATE publish_requests SET status = 'expired', decided_at = sqlc.arg(decided_at)
WHERE owner_id = sqlc.arg(owner_id) AND machine_id = sqlc.arg(machine_id) AND status = 'open'
RETURNING id, artifact_id, session_id;
