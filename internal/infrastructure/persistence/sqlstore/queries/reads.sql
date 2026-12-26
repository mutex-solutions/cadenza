-- What agents picked up and read: taking back a reply, handing an answer
-- over, and the versions of artifacts a session knows.

-- name: DeleteUndeliveredReply :execrows
-- Only while the agent has not picked the reply up; 0 rows means it has, or
-- it is gone.
DELETE FROM replies WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND delivered_at IS NULL;

-- name: MarkReplyDelivered :execrows
-- 0 rows means it was already delivered, or taken back meanwhile.
UPDATE replies SET delivered_at = sqlc.arg(delivered_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND delivered_at IS NULL;

-- name: RecordRead :exec
-- Keeps the highest version the session knows of.
INSERT INTO artifact_reads (owner_id, session_id, artifact_id, version, updated_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(session_id), sqlc.arg(artifact_id), sqlc.arg(version), sqlc.arg(updated_at))
ON CONFLICT (session_id, artifact_id) DO UPDATE SET version = excluded.version, updated_at = excluded.updated_at
WHERE excluded.version > artifact_reads.version;

-- name: InboxState :one
-- The inbox's first read, in one query: the session's acknowledged cursor (0
-- when unset) and whether an artifact it read has a newer version.
SELECT CAST(COALESCE((SELECT c.acked_seq FROM session_cursors c WHERE c.session_id = sqlc.arg(session_id)), 0) AS BIGINT) AS acked_seq,
  CAST(CASE WHEN EXISTS (SELECT 1 FROM artifact_reads r JOIN threads t ON t.id = r.artifact_id AND t.owner_id = r.owner_id
    WHERE r.owner_id = sqlc.arg(owner_id) AND r.session_id = sqlc.arg(session_id) AND CASE WHEN t.question_posts = 0 THEN t.next_seq - 1
      ELSE COALESCE((SELECT MAX(p.seq) FROM posts p WHERE p.thread_id = t.id AND NOT p.question), 0) END > r.version)
    THEN 1 ELSE 0 END AS BIGINT) AS updates;

-- name: ArtifactUpdates :many
-- Artifacts the session read that have a newer version since, newest change
-- first. A post that is only a question is no version (see ListThreadsPage).
WITH updates AS (
SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at, t.read_at, t.author,
  t.kind, t.unpublished, t.summary, COALESCE(m.name, '') AS machine_name, COALESCE(s.agent, '') AS agent,
  t.post_count, t.open_questions, r.version AS known_version,
  CAST(CASE WHEN t.question_posts = 0 THEN t.next_seq - 1
    ELSE COALESCE((SELECT MAX(p.seq) FROM posts p WHERE p.thread_id = t.id AND NOT p.question), 0) END AS BIGINT) AS latest_version
FROM artifact_reads r
JOIN threads t ON t.id = r.artifact_id AND t.owner_id = r.owner_id
LEFT JOIN machines m ON m.id = t.machine_id
LEFT JOIN agent_sessions s ON s.id = t.session_id
WHERE r.owner_id = sqlc.arg(owner_id) AND r.session_id = sqlc.arg(session_id) AND CASE WHEN t.question_posts = 0 THEN t.next_seq - 1
  ELSE COALESCE((SELECT MAX(p.seq) FROM posts p WHERE p.thread_id = t.id AND NOT p.question), 0) END > r.version
ORDER BY t.updated_at DESC, t.id DESC
LIMIT CAST(sqlc.arg(row_limit) AS BIGINT) OFFSET CAST(sqlc.arg(row_offset) AS BIGINT)
)
SELECT u.*, COALESCE(v.author_id, '') AS author_id, COALESCE(v.author_agent, '') AS author_agent,
  CAST(COALESCE(v.restored_from, 0) AS BIGINT) AS restored_from, COALESCE(h.handle, '') AS handle
FROM updates u
LEFT JOIN posts v ON v.owner_id = u.owner_id AND v.thread_id = u.id AND v.seq = u.latest_version
LEFT JOIN share_profiles h ON h.owner_id = v.author_id
ORDER BY u.updated_at DESC, u.id DESC;
