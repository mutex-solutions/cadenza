-- name: GetKeepSharp :one
SELECT sharp FROM picture_settings WHERE owner_id = sqlc.arg(owner_id);

-- name: SetKeepSharp :exec
INSERT INTO picture_settings (owner_id, sharp, updated_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(sharp), sqlc.arg(updated_at))
ON CONFLICT (owner_id) DO UPDATE SET sharp = excluded.sharp, updated_at = excluded.updated_at;
