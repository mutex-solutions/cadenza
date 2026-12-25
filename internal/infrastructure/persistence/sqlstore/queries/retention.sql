-- name: GetRetention :one
SELECT archived_days FROM retention_settings WHERE owner_id = sqlc.arg(owner_id);

-- name: SetRetention :exec
INSERT INTO retention_settings (owner_id, archived_days, updated_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(archived_days), sqlc.arg(updated_at))
ON CONFLICT (owner_id) DO UPDATE SET archived_days = excluded.archived_days, updated_at = excluded.updated_at;

-- name: RetentionPolicies :many
SELECT owner_id, archived_days FROM retention_settings WHERE archived_days > 0 ORDER BY owner_id;

-- name: ArchivedBefore :many
-- What an agent archived counts from when the owner saw it in Archived.
SELECT t.id FROM threads t
WHERE t.owner_id = sqlc.arg(owner_id) AND t.status = 'archived' AND t.updated_at <= sqlc.arg(before)
  AND NOT EXISTS (SELECT 1 FROM agent_archives a WHERE a.owner_id = t.owner_id AND a.artifact_id = t.id
    AND (a.seen_at = 0 OR a.seen_at > sqlc.arg(before)))
ORDER BY t.updated_at, t.id LIMIT CAST(sqlc.arg(max_rows) AS BIGINT);

-- name: DueDeletions :many
SELECT owner_id, artifact_id FROM deleted_artifacts WHERE deleted_at <= sqlc.arg(before)
ORDER BY deleted_at, artifact_id LIMIT CAST(sqlc.arg(max_rows) AS BIGINT);

-- name: ArtifactFileRefs :many
SELECT sha256 FROM artifact_files WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id);

-- name: PurgeAttachments :exec
DELETE FROM attachments WHERE post_id IN (SELECT id FROM posts WHERE thread_id = sqlc.arg(thread_id) AND owner_id = sqlc.arg(owner_id));

-- name: PurgePosts :exec
DELETE FROM posts WHERE thread_id = sqlc.arg(thread_id) AND owner_id = sqlc.arg(owner_id);

-- name: PurgeQuestions :exec
DELETE FROM questions WHERE thread_id = sqlc.arg(thread_id) AND owner_id = sqlc.arg(owner_id);

-- name: PurgeReplies :exec
DELETE FROM replies WHERE thread_id = sqlc.arg(thread_id) AND owner_id = sqlc.arg(owner_id);

-- name: PurgeArtifactReads :exec
DELETE FROM artifact_reads WHERE artifact_id = sqlc.arg(artifact_id) AND owner_id = sqlc.arg(owner_id);

-- name: PurgeArtifactRequests :exec
DELETE FROM access_requests WHERE artifact_id = sqlc.arg(artifact_id) AND owner_id = sqlc.arg(owner_id);

-- name: PurgeArtifactFiles :exec
DELETE FROM artifact_files WHERE thread_id = sqlc.arg(thread_id) AND owner_id = sqlc.arg(owner_id);

-- name: PurgeNotifications :exec
DELETE FROM notifications WHERE thread_id = sqlc.arg(thread_id) AND owner_id = sqlc.arg(owner_id);

-- name: PurgeDeletedArtifact :exec
DELETE FROM deleted_artifacts WHERE artifact_id = sqlc.arg(artifact_id) AND owner_id = sqlc.arg(owner_id);

-- name: FileReferenced :one
-- Whether any artifact or canvas draft of the owner still uses the owner's
-- file: a deleted artifact keeps its draft's files while it can be brought
-- back. Held copies are searched for all files at once (sqlstore/filecontent.go).
SELECT CAST((SELECT COUNT(*) FROM artifact_files f WHERE f.owner_id = sqlc.arg(owner_id) AND f.sha256 = sqlc.arg(sha256))
  + (SELECT COUNT(*) FROM drafts d WHERE d.owner_id = sqlc.arg(owner_id) AND d.files LIKE '%' || sqlc.arg(sha256) || '%')
  + (SELECT COUNT(*) FROM deleted_artifacts x WHERE x.owner_id = sqlc.arg(owner_id) AND x.snapshot LIKE '%' || sqlc.arg(sha256) || '%')
  AS BIGINT);

-- name: ArtifactContent :one
-- How many versions and replies are stored of an artifact.
SELECT CAST((SELECT COUNT(*) FROM posts p WHERE p.owner_id = sqlc.arg(owner_id) AND p.thread_id = sqlc.arg(thread_id))
  + (SELECT COUNT(*) FROM replies r WHERE r.owner_id = sqlc.arg(owner_id) AND r.thread_id = sqlc.arg(thread_id))
  AS BIGINT);

-- name: ForgetFile :exec
DELETE FROM files WHERE owner_id = sqlc.arg(owner_id) AND sha256 = sqlc.arg(sha256);

-- name: ForgetFileUploads :exec
DELETE FROM file_uploads WHERE owner_id = sqlc.arg(owner_id) AND sha256 = sqlc.arg(sha256);

-- name: FileHolders :one
SELECT CAST(COUNT(*) AS BIGINT) FROM files WHERE sha256 = sqlc.arg(sha256);

-- name: AddPendingFile :exec
INSERT INTO pending_file_deletions (sha256) VALUES (sqlc.arg(sha256)) ON CONFLICT (sha256) DO NOTHING;

-- name: ListPendingFiles :many
-- A file somebody has again is not to be deleted; its mark says that an
-- earlier delete may still be carried out.
SELECT p.sha256 FROM pending_file_deletions p WHERE p.sha256 NOT IN (SELECT f.sha256 FROM files f)
AND p.sha256 > sqlc.arg(after_sha256)
ORDER BY p.sha256 LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: FilePending :one
SELECT CAST(COUNT(*) AS BIGINT) FROM pending_file_deletions WHERE sha256 = sqlc.arg(sha256);

-- name: ClearPendingFile :exec
DELETE FROM pending_file_deletions WHERE sha256 = sqlc.arg(sha256);
