-- The owner's uploads and canvases: drafts, and what deleting an artifact
-- removes with it.

-- name: CreateDraft :exec
INSERT INTO drafts (id, owner_id, artifact_id, title, body, files, created_at, updated_at, client_id, client_name, revision, base_version)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(title), sqlc.arg(body), sqlc.arg(files),
  sqlc.arg(created_at), sqlc.arg(updated_at), sqlc.arg(client_id), sqlc.arg(client_name), sqlc.arg(revision),
  sqlc.arg(base_version));

-- name: GetDraft :one
SELECT * FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: GetArtifactDraft :one
SELECT * FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND artifact_id <> '';

-- name: LockDraft :execrows
-- Takes the draft's row lock until the transaction ends, as LockThread does.
UPDATE drafts SET title = title WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: UpdateDraft :execrows
UPDATE drafts SET title = sqlc.arg(title), body = sqlc.arg(body), files = sqlc.arg(files),
  updated_at = sqlc.arg(updated_at), revision = revision + 1, base_version = sqlc.arg(base_version)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: DeleteDraft :exec
DELETE FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: ListDrafts :many
-- What the library lists of each draft: never the body or files. Every
-- draft: spec.MaxDrafts bounds them.
SELECT id, artifact_id, title, created_at, updated_at, client_id, client_name FROM drafts WHERE owner_id = sqlc.arg(owner_id)
ORDER BY updated_at DESC, id DESC;

-- name: CountDrafts :one
SELECT CAST(COUNT(*) AS BIGINT) FROM drafts WHERE owner_id = sqlc.arg(owner_id);

-- name: RecordDeletedArtifact :exec
INSERT INTO deleted_artifacts (owner_id, artifact_id, kind, deleted_at, snapshot)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(kind), sqlc.arg(deleted_at), sqlc.arg(snapshot));

-- name: CountDeletedArtifact :one
SELECT CAST(COUNT(*) AS BIGINT) FROM deleted_artifacts WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: DeleteThread :execrows
DELETE FROM threads WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: DeleteArtifactStars :exec
-- Every owner's stars on the artifact: stars has no foreign key.
DELETE FROM stars WHERE artifact_id = sqlc.arg(artifact_id);

-- name: ArtifactGrants :many
SELECT id FROM grants WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: DeleteArtifactGrants :exec
DELETE FROM grants WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: ArtifactOpenRequests :many
SELECT id FROM access_requests WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND status = 'open';

-- name: CloseArtifactPublishRequests :many
-- Nothing is left to publish or send. One the owner allowed already
-- ('publishing') is left to finish, or to close when its copy fails.
UPDATE publish_requests SET status = 'expired'
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND status = 'open'
RETURNING id;

-- name: CloseArtifactRequests :exec
UPDATE access_requests SET status = 'expired'
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND status = 'open';
