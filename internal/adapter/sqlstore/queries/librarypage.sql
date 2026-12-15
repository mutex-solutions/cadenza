-- name: AddStar :execrows
INSERT INTO stars (owner_id, artifact_id, created_at) VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(created_at))
ON CONFLICT (owner_id, artifact_id) DO NOTHING;

-- name: RemoveStar :execrows
DELETE FROM stars WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: GetBlockNames :one
SELECT block_names FROM threads WHERE id = sqlc.arg(id);

-- name: SetBlockNames :exec
UPDATE threads SET block_names = sqlc.arg(block_names) WHERE id = sqlc.arg(id);
