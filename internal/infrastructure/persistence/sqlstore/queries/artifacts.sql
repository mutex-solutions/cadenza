-- The owner's uploads and canvases: drafts, and what deleting an artifact
-- removes with it.

-- name: CreateDraft :exec
INSERT INTO drafts (id, owner_id, artifact_id, title, body, files, created_at, updated_at, client_id)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(title), sqlc.arg(body), sqlc.arg(files),
  sqlc.arg(created_at), sqlc.arg(updated_at), sqlc.arg(client_id));

-- name: GetDraft :one
SELECT * FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: GetArtifactDraft :one
SELECT * FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND artifact_id <> '';

-- name: LockDraft :execrows
-- Takes the draft's row lock until the transaction ends, as LockThread does.
UPDATE drafts SET title = title WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: UpdateDraft :execrows
UPDATE drafts SET title = sqlc.arg(title), body = sqlc.arg(body), files = sqlc.arg(files),
  updated_at = sqlc.arg(updated_at), revision = revision + 1
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: DeleteDraft :exec
DELETE FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: ListDrafts :many
-- What the library lists of each draft: never the body or files, and the
-- name of the phone or browser it was started on. Every draft:
-- spec.MaxDrafts bounds them.
SELECT d.id, d.artifact_id, d.title, d.created_at, d.updated_at, d.client_id,
  CAST(COALESCE(sd.name, td.name, '') AS TEXT) AS client_name
FROM drafts d
LEFT JOIN signin_devices sd ON sd.id = d.client_id AND sd.owner_id = d.owner_id
LEFT JOIN trusted_devices td ON td.id = d.client_id AND td.owner_id = d.owner_id
WHERE d.owner_id = sqlc.arg(owner_id)
ORDER BY d.updated_at DESC, d.id DESC;

-- name: CountDrafts :one
SELECT CAST(COUNT(*) AS BIGINT) FROM drafts WHERE owner_id = sqlc.arg(owner_id);

-- name: RecordDeletedArtifact :exec
INSERT INTO deleted_artifacts (owner_id, artifact_id, kind, deleted_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(kind), sqlc.arg(deleted_at));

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

-- name: CloseArtifactRequests :exec
UPDATE access_requests SET status = 'expired'
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND status = 'open';
