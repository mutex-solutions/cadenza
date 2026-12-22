-- name: AddStar :execrows
INSERT INTO stars (owner_id, artifact_id, created_at) VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(created_at))
ON CONFLICT (owner_id, artifact_id) DO NOTHING;

-- name: RemoveStar :execrows
DELETE FROM stars WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: GetBlockNames :one
SELECT block_names FROM threads WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: SetBlockNames :exec
UPDATE threads SET block_names = sqlc.arg(block_names), block_words = sqlc.arg(block_words) WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: LibraryPlaces :many
-- The owner's machine names, agents and repos, which search matches in Go.
SELECT 'machine' AS kind, m.id AS value, m.name FROM machines m WHERE m.owner_id = sqlc.arg(owner_id)
UNION ALL
SELECT DISTINCT 'agent', s.agent, '' FROM agent_sessions s WHERE s.owner_id = sqlc.arg(owner_id)
UNION ALL
SELECT DISTINCT 'repo', r.repo, '' FROM agent_sessions r WHERE r.owner_id = sqlc.arg(owner_id);
