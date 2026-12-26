-- What is counted and looked through before an artifact's first share.

-- name: PostBefore :one
SELECT * FROM posts WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) AND seq < sqlc.arg(before)
ORDER BY seq DESC LIMIT 1;

-- name: CountVersions :one
SELECT COUNT(*) FROM posts
WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) AND seq <= sqlc.arg(seq) AND NOT question;

-- name: ListReplyFiles :many
SELECT kind, files FROM replies WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) ORDER BY seq;
