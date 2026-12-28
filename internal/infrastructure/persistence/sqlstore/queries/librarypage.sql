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
-- The owner's machine names, and each agent with each repo it worked in
-- (value and name), which search matches in Go.
SELECT 'machine' AS kind, m.id AS value, m.name FROM machines m WHERE m.owner_id = sqlc.arg(owner_id)
UNION ALL
SELECT DISTINCT 'session', s.agent, s.repo FROM agent_sessions s WHERE s.owner_id = sqlc.arg(owner_id);

-- name: LibraryAgents :many
-- The agents with work of their own that isn't archived. It stops at the
-- first artifact of each agent.
SELECT a.agent FROM (SELECT DISTINCT d.agent FROM agent_sessions d WHERE d.owner_id = sqlc.arg(owner_id) AND d.agent <> '') a
WHERE EXISTS (SELECT 1 FROM agent_sessions s JOIN threads t ON t.session_id = s.id
  WHERE s.owner_id = sqlc.arg(owner_id) AND s.agent = a.agent AND t.owner_id = s.owner_id AND t.author = 'agent' AND t.status <> 'archived');
