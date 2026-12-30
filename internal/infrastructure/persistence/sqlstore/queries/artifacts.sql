-- The owner's uploads and canvases: drafts, and what deleting an artifact
-- removes with it.

-- name: CreateDraft :exec
INSERT INTO drafts (id, owner_id, artifact_id, title, body, files, created_at, updated_at, client_id, client_name, revision, base_version,
  live, kept_revision, only_owner, mention_seq)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(title), sqlc.arg(body), sqlc.arg(files),
  sqlc.arg(created_at), sqlc.arg(updated_at), sqlc.arg(client_id), sqlc.arg(client_name), sqlc.arg(revision),
  sqlc.arg(base_version), sqlc.arg(live), sqlc.arg(kept_revision), sqlc.arg(only_owner),
  COALESCE(NULLIF(CAST(sqlc.arg(mention_seq) AS BIGINT), 0),
    (SELECT mc.seq FROM mention_clock mc WHERE mc.id = 1 AND EXISTS
    (SELECT 1 FROM share_profiles p WHERE p.owner_id = sqlc.arg(owner_id) AND p.handle <> '')), -1));

-- name: AddDraft :execrows
-- CreateDraft, for an account that is still there and not suspended.
INSERT INTO drafts (id, owner_id, artifact_id, title, body, files, created_at, updated_at, client_id, client_name, revision, base_version,
  live, kept_revision, only_owner, mention_seq)
SELECT sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(title), sqlc.arg(body), sqlc.arg(files),
  sqlc.arg(created_at), sqlc.arg(updated_at), sqlc.arg(client_id), sqlc.arg(client_name), sqlc.arg(revision),
  sqlc.arg(base_version), sqlc.arg(live), sqlc.arg(kept_revision), sqlc.arg(only_owner),
  COALESCE(NULLIF(CAST(sqlc.arg(mention_seq) AS BIGINT), 0),
    (SELECT mc.seq FROM mention_clock mc WHERE mc.id = 1 AND EXISTS
    (SELECT 1 FROM share_profiles p WHERE p.owner_id = sqlc.arg(owner_id) AND p.handle <> '')), -1)
WHERE EXISTS (SELECT 1 FROM accounts a WHERE a.id = sqlc.arg(owner_id) AND a.suspended_at IS NULL);

-- name: GetDraft :one
SELECT * FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: GetArtifactDraft :one
SELECT * FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND artifact_id <> '';

-- name: LockDraft :execrows
-- Takes the draft's row lock until the transaction ends, as LockThread does.
UPDATE drafts SET title = title WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: UpdateDraft :execrows
UPDATE drafts SET title = sqlc.arg(title), body = sqlc.arg(body), files = sqlc.arg(files),
  updated_at = sqlc.arg(updated_at), revision = revision + 1, base_version = sqlc.arg(base_version),
  live = sqlc.arg(live), only_owner = sqlc.arg(only_owner),
  mention_seq = CASE WHEN body = sqlc.arg(body) THEN mention_seq ELSE
    COALESCE((SELECT mc.seq FROM mention_clock mc WHERE mc.id = 1 AND EXISTS
      (SELECT 1 FROM share_profiles p WHERE p.owner_id = sqlc.arg(owner_id) AND p.handle <> '')), -1) END
WHERE drafts.owner_id = sqlc.arg(owner_id) AND drafts.id = sqlc.arg(id);

-- name: MarkDraftKept :execrows
-- The draft's text is a version of the canvas now, or holds nothing to keep.
-- The revision stays: the editor goes on saving to the same draft.
UPDATE drafts SET artifact_id = sqlc.arg(artifact_id), base_version = sqlc.arg(base_version), kept_revision = revision
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- The casts tell sqlc the IDs are text. Concatenating the empty string
-- removes the casts' SQLite affinity so the index can seek all three keys.
-- name: ListDraftsToKeep :many
-- Live drafts of every account with text that is no version yet and no save
-- since the given time, the longest waiting first, after a given one.
SELECT owner_id, id, updated_at FROM drafts
WHERE live AND revision <> kept_revision AND updated_at <= sqlc.arg(idle_since)
  AND (updated_at, id, owner_id) > (sqlc.arg(after_at),
    CAST(sqlc.arg(after_id) AS TEXT) || '', CAST(sqlc.arg(after_owner) AS TEXT) || '')
ORDER BY updated_at, id, owner_id
LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: DeleteDraft :exec
DELETE FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: ListDrafts :many
-- What the library lists of each draft: never the files, and of the body only
-- the start of one without a title, which is called by its first line.
SELECT id, artifact_id, title, created_at, updated_at, client_id, client_name, revision, live, kept_revision,
  CAST(CASE WHEN TRIM(title) = '' AND artifact_id = '' THEN SUBSTR(body, 1, 2000) ELSE '' END AS TEXT) AS body_start
FROM drafts WHERE owner_id = sqlc.arg(owner_id)
ORDER BY updated_at DESC, id DESC;

-- name: ListNewDraftTexts :many
-- The words of the drafts with no canvas behind them, to search them: a few
-- at a time, by id, after a given one.
SELECT id, title, body FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = '' AND id > sqlc.arg(after_id)
ORDER BY id LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: CountDrafts :one
-- Drafts with no canvas behind them: spec.MaxDrafts bounds these.
SELECT CAST(COUNT(*) AS BIGINT) FROM drafts WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = '';

-- name: CountArtifactsAndDrafts :one
-- The artifacts and the drafts that will become one, counted at one moment.
SELECT CAST((SELECT COUNT(*) FROM threads t WHERE t.owner_id = sqlc.arg(owner_id))
  + (SELECT COUNT(*) FROM drafts d WHERE d.owner_id = sqlc.arg(owner_id) AND d.artifact_id = '') AS BIGINT) AS n;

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
