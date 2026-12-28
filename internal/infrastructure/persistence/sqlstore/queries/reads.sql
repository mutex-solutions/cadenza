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
