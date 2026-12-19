-- name: CreateEmailCode :exec
INSERT INTO email_codes (attempt_hash, link_hash, purpose, email, owner_id, code_hash, binding_hash, data, created_at, expires_at)
VALUES (sqlc.arg(attempt_hash), sqlc.arg(link_hash), sqlc.arg(purpose), sqlc.arg(email), sqlc.arg(owner_id), sqlc.arg(code_hash),
        sqlc.arg(binding_hash), sqlc.arg(data), sqlc.arg(created_at), sqlc.arg(expires_at));

-- name: RetireEmailCodes :exec
UPDATE email_codes SET used_at = sqlc.arg(used_at)
WHERE email = sqlc.arg(email) AND purpose = sqlc.arg(purpose) AND used_at IS NULL;

-- Counts one more code checked against a live attempt, before it is
-- checked: the cap holds however many guesses arrive at once.
-- name: TryEmailCode :one
UPDATE email_codes SET tries = tries + 1
WHERE attempt_hash = sqlc.arg(attempt_hash) AND purpose = sqlc.arg(purpose) AND used_at IS NULL
  AND expires_at > sqlc.arg(now) AND tries < sqlc.arg(max_tries)
RETURNING *;

-- name: UseEmailCode :execrows
UPDATE email_codes SET used_at = sqlc.arg(used_at) WHERE attempt_hash = sqlc.arg(attempt_hash) AND used_at IS NULL;

-- name: TakeEmailLink :one
UPDATE email_codes SET used_at = sqlc.arg(used_at)
WHERE link_hash = sqlc.arg(link_hash) AND purpose = sqlc.arg(purpose) AND used_at IS NULL
  AND expires_at > sqlc.arg(now) AND tries < sqlc.arg(max_tries)
RETURNING *;

-- name: DeleteOldEmailCodes :execrows
DELETE FROM email_codes WHERE expires_at <= sqlc.arg(now) OR used_at IS NOT NULL;
