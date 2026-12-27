-- An artifact opened to other people: who may open it, their own marks and the
-- trace of what was done on it.

-- name: ReachShared :one
-- What person may do with somebody else's artifact, once they are in; with the
-- state 'invited', whether they may answer. No row for everything they may not
-- know exists. Every condition that closes an artifact is here;
-- AppendEventForAll (other.sql) has them for everybody at once.
SELECT p.owner_id, p.role FROM share_people p
JOIN threads t ON t.id = p.artifact_id AND t.owner_id = p.owner_id
JOIN accounts o ON o.id = p.owner_id AND o.suspended_at IS NULL
JOIN accounts m ON m.id = p.person_id AND m.suspended_at IS NULL
WHERE p.artifact_id = sqlc.arg(artifact_id) AND p.person_id = sqlc.arg(person_id)
  AND p.owner_id <> p.person_id AND p.state = sqlc.arg(state) AND p.role IN ('view', 'edit')
  AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = p.owner_id AND b.person_id = p.person_id)
  AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = p.person_id AND b.person_id = p.owner_id)
  AND NOT EXISTS (SELECT 1 FROM artifact_takedowns d WHERE d.artifact_id = p.artifact_id);

-- name: SaveSharePerson :exec
-- The owner's giving by name brings back somebody they removed; a link never does.
INSERT INTO share_people (owner_id, artifact_id, person_id, role, state, came_by, sent_to_sealed, ends_at, created_at, accepted_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(person_id), sqlc.arg(role), sqlc.arg(state), sqlc.arg(came_by),
  sqlc.arg(sent_to_sealed), sqlc.arg(ends_at), sqlc.arg(created_at), sqlc.arg(accepted_at))
ON CONFLICT (artifact_id, person_id) DO UPDATE SET role = excluded.role, state = excluded.state, came_by = excluded.came_by,
  sent_to_sealed = excluded.sent_to_sealed, ends_at = excluded.ends_at, accepted_at = excluded.accepted_at
WHERE share_people.owner_id = excluded.owner_id AND (share_people.state <> 'removed' OR excluded.came_by <> 'link');

-- name: AcceptShareInvite :execrows
-- Only what waits is accepted: not what was removed, declined or has ended meanwhile.
UPDATE share_people SET state = 'in', accepted_at = sqlc.arg(at)
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND person_id = sqlc.arg(person_id)
  AND state = 'invited' AND (ends_at = 0 OR ends_at > sqlc.arg(at));

-- name: ListSharePeople :many
-- Everybody with a row, and whether their account or a block closes it now.
SELECT sqlc.embed(p), CAST(CASE WHEN m.id IS NULL OR m.suspended_at IS NOT NULL
    OR EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = p.owner_id AND b.person_id = p.person_id)
    OR EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = p.person_id AND b.person_id = p.owner_id)
  THEN 1 ELSE 0 END AS BIGINT) AS closed
FROM share_people p LEFT JOIN accounts m ON m.id = p.person_id
WHERE p.owner_id = sqlc.arg(owner_id) AND p.artifact_id = sqlc.arg(artifact_id)
ORDER BY p.created_at, p.person_id;

-- name: CountEditors :one
-- Everybody who can edit the artifact, or can by accepting. Suspended people
-- count, since they come back without being let in again, and so do declined
-- ones, whom the owner still sees as invited. An address that was invited counts
-- whether or not it has an account.
SELECT CAST((SELECT COUNT(*) FROM share_people p
  WHERE p.owner_id = sqlc.arg(owner_id) AND p.artifact_id = sqlc.arg(artifact_id) AND p.role = 'edit'
    AND (p.state = 'in' OR (p.state IN ('invited', 'declined') AND (p.ends_at = 0 OR p.ends_at > sqlc.arg(now)))))
  + (SELECT COUNT(*) FROM share_links l
  WHERE l.owner_id = sqlc.arg(owner_id) AND l.artifact_id = sqlc.arg(artifact_id) AND l.role = 'edit' AND l.sent_to_sealed <> ''
    AND l.used_at = 0 AND l.off_at = 0 AND l.deleted_at = 0 AND (l.ends_at = 0 OR l.ends_at > sqlc.arg(now))) AS BIGINT) AS editors;

-- name: ListSharedWith :many
SELECT * FROM share_people WHERE owner_id = sqlc.arg(owner_id) AND person_id = sqlc.arg(person_id) ORDER BY artifact_id;

-- name: SetShareState :exec
-- Who was in keeps no accepted_at, so on a row that says declined or removed it
-- still is when they said no.
UPDATE share_people SET accepted_at = CASE WHEN state = 'in' THEN 0 ELSE accepted_at END, state = sqlc.arg(state)
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND person_id = sqlc.arg(person_id);

-- name: RemoveSharePeople :exec
UPDATE share_people SET accepted_at = CASE WHEN state = 'in' THEN 0 ELSE accepted_at END, state = 'removed'
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: DeleteShareLinks :exec
UPDATE share_links SET deleted_at = sqlc.arg(deleted_at)
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND deleted_at = 0;

-- name: ListSharedByOwner :many
-- Everybody who is in an artifact of the owner's, or invited to one.
SELECT * FROM share_people WHERE owner_id = sqlc.arg(owner_id) AND state IN ('in', 'invited') ORDER BY artifact_id, person_id;

-- name: TakeDownArtifact :execrows
-- A deleted one too, until its purge: undoing the delete must not open it
-- again. Of two at the same moment the second changes nothing.
INSERT INTO artifact_takedowns (artifact_id, owner_id, at)
SELECT x.id, x.owner_id, sqlc.arg(at) FROM (
  SELECT t.id, t.owner_id FROM threads t WHERE t.id = sqlc.arg(artifact_id) AND t.owner_id = sqlc.arg(owner_id)
  UNION
  SELECT d.artifact_id, d.owner_id FROM deleted_artifacts d WHERE d.artifact_id = sqlc.arg(artifact_id) AND d.owner_id = sqlc.arg(owner_id)) x
WHERE 1 = 1
ON CONFLICT (artifact_id) DO NOTHING;

-- name: CloseHeldPages :many
-- Removes what an address on this server opens of the artifact: its public pages
-- and copies by link. One that was not confirmed yet has no remote_id: whoever
-- is making it looks for the takedown when it finishes.
UPDATE copies SET removed_at = CAST(sqlc.arg(removed_at) AS BIGINT)
WHERE copies.owner_id = sqlc.arg(owner_id) AND copies.removed_at IS NULL AND copies.audience IN ('public', 'link')
  AND copies.id IN (SELECT s.remote_id FROM sent_copies s
    WHERE s.owner_id = sqlc.arg(owner_id) AND s.artifact_id = sqlc.arg(artifact_id) AND s.removed_at IS NULL AND s.remote_id <> '')
RETURNING copies.id;

-- name: ArtifactDown :one
SELECT CAST(CASE WHEN EXISTS (SELECT 1 FROM artifact_takedowns d WHERE d.artifact_id = t.id) THEN 1 ELSE 0 END AS BIGINT) AS down
FROM threads t WHERE t.id = sqlc.arg(artifact_id) AND t.owner_id = sqlc.arg(owner_id);

-- name: MarkMemberRead :exec
INSERT INTO member_marks (owner_id, artifact_id, person_id, read_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(person_id), sqlc.arg(read_at))
ON CONFLICT (artifact_id, person_id) DO UPDATE SET read_at = excluded.read_at;

-- name: StarForMember :exec
INSERT INTO member_marks (owner_id, artifact_id, person_id, starred_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(person_id), sqlc.arg(starred_at))
ON CONFLICT (artifact_id, person_id) DO UPDATE SET starred_at = excluded.starred_at;

-- name: GetMemberMarks :one
SELECT read_at, starred_at FROM member_marks
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND person_id = sqlc.arg(person_id);

-- name: AddMemberUsage :one
-- day is a day, or a minute of it for the versions in a minute: 2026-12-26 and
-- 2026-12-26T17:04.
INSERT INTO member_usage (owner_id, person_id, day, bytes, versions)
VALUES (sqlc.arg(owner_id), sqlc.arg(person_id), sqlc.arg(day), sqlc.arg(bytes), sqlc.arg(versions))
ON CONFLICT (owner_id, person_id, day) DO UPDATE SET bytes = member_usage.bytes + excluded.bytes,
  versions = member_usage.versions + excluded.versions
RETURNING bytes, versions;

-- name: ForgetMemberUsage :exec
-- The days and minutes before these; both sort as text.
DELETE FROM member_usage WHERE owner_id = sqlc.arg(owner_id) AND person_id = sqlc.arg(person_id)
  AND day <> sqlc.arg(day) AND day < sqlc.arg(minute);

-- name: HasOpened :one
-- The reader holds the artifact lock until it writes the line.
SELECT CAST(CASE WHEN EXISTS (SELECT 1 FROM trace WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id)
  AND action = 'opened' AND actor_kind = 'agent' AND actor_id = sqlc.arg(actor_id) AND version = sqlc.arg(version)) THEN 1 ELSE 0 END AS BIGINT) AS opened;

-- name: AddTrace :exec
INSERT INTO trace (owner_id, artifact_id, actor_kind, actor_id, for_person, action, subject_kind, subject_id,
  link_id, version, question_no, role_from, role_to, at)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(actor_kind), sqlc.arg(actor_id), sqlc.arg(for_person), sqlc.arg(action),
  sqlc.arg(subject_kind), sqlc.arg(subject_id), sqlc.arg(link_id), sqlc.arg(version), sqlc.arg(question_no), sqlc.arg(role_from),
  sqlc.arg(role_to), sqlc.arg(at));

-- name: ListTrace :many
-- The lines before a number, newest first, with the name of the agent: the
-- session's, or for a copy the one that sent it.
SELECT sqlc.embed(x), CAST(COALESCE(s.agent, c.sent_by, '') AS TEXT) AS agent
FROM trace x
LEFT JOIN agent_sessions s ON x.actor_kind = 'agent' AND s.id = x.actor_id AND s.owner_id = x.for_person
LEFT JOIN sent_copies c ON x.actor_kind = 'agent' AND x.subject_kind = 'copy' AND c.id = x.subject_id AND c.owner_id = x.owner_id
WHERE x.owner_id = sqlc.arg(owner_id) AND x.artifact_id = sqlc.arg(artifact_id) AND x.seq < sqlc.arg(before)
  AND x.action <> sqlc.arg(omit_action)
ORDER BY x.seq DESC LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: PurgeSharePeople :exec
DELETE FROM share_people WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: PurgeShareLinks :exec
DELETE FROM share_links WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: PurgeArtifactTakedown :exec
DELETE FROM artifact_takedowns WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: PurgeMemberMarks :exec
DELETE FROM member_marks WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: PurgeTrace :exec
DELETE FROM trace WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: SetMemberAgents :exec
UPDATE share_people SET agents_off = sqlc.arg(agents_off)
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND person_id = sqlc.arg(person_id) AND state = 'in';

-- name: ExpireMemberRequests :many
-- An empty person ends every member's requests when the artifact goes.
UPDATE access_requests SET status = 'expired'
WHERE access_requests.artifact_id = sqlc.arg(artifact_id) AND access_requests.status = 'open'
  AND access_requests.owner_id IN (SELECT p.person_id FROM share_people p
    WHERE p.owner_id = sqlc.arg(original_owner) AND p.artifact_id = sqlc.arg(artifact_id)
      AND (sqlc.arg(person_id) = '' OR p.person_id = sqlc.arg(person_id)))
RETURNING owner_id, session_id, id;
