-- Agents archiving work: who did it, and what keeps them from it.

-- name: SaveAgentArchive :exec
INSERT INTO agent_archives (owner_id, artifact_id, agent, archived_at, was_status)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(agent), sqlc.arg(archived_at), sqlc.arg(was_status))
ON CONFLICT (owner_id, artifact_id) DO UPDATE SET agent = excluded.agent, archived_at = excluded.archived_at,
  was_status = excluded.was_status, seen_at = 0;

-- name: GetAgentArchive :one
SELECT * FROM agent_archives WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: EndAgentArchive :exec
DELETE FROM agent_archives WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: SeeAgentArchive :exec
-- Only the archiving that was on screen: brought back and archived again, the
-- artifact has to be seen again.
UPDATE agent_archives SET seen_at = sqlc.arg(seen_at)
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND archived_at = sqlc.arg(archived_at)
  AND seen_at = 0;

-- name: AgentsArchiveOthers :one
SELECT agents_archive_others FROM retention_settings WHERE owner_id = sqlc.arg(owner_id);

-- name: SetAgentsArchiveOthers :exec
INSERT INTO retention_settings (owner_id, archived_days, updated_at, agents_archive_others)
VALUES (sqlc.arg(owner_id), 0, sqlc.arg(updated_at), sqlc.arg(allowed))
ON CONFLICT (owner_id) DO UPDATE SET agents_archive_others = excluded.agents_archive_others, updated_at = excluded.updated_at;

-- name: MarkUnsent :exec
INSERT INTO unsent_marks (owner_id, artifact_id, client_id, marked_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(client_id), sqlc.arg(marked_at))
ON CONFLICT (owner_id, artifact_id, client_id) DO UPDATE SET marked_at = excluded.marked_at;

-- name: ClearUnsent :exec
DELETE FROM unsent_marks
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND client_id = sqlc.arg(client_id);

-- name: UnsentSince :one
SELECT CAST(COUNT(*) AS BIGINT) FROM unsent_marks
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND marked_at > sqlc.arg(since);

-- name: PurgeUnsentMarks :exec
DELETE FROM unsent_marks WHERE artifact_id = sqlc.arg(artifact_id) AND owner_id = sqlc.arg(owner_id);

-- name: ShareRequestWaits :one
-- A no counts for a moment longer: until then the agent is told it waits.
SELECT CAST(COUNT(*) AS BIGINT) FROM publish_requests
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id)
  AND (status IN ('open', 'publishing') OR status = 'denied' AND decided_at > sqlc.arg(denied_after));
