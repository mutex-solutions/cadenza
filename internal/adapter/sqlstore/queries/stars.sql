-- name: AddStar :execrows
INSERT INTO stars (owner_id, artifact_id, created_at) VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(created_at))
ON CONFLICT (owner_id, artifact_id) DO NOTHING;

-- name: RemoveStar :execrows
DELETE FROM stars WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);
