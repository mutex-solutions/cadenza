-- What is counted and looked through before an artifact's first share.

-- name: PostsBefore :many
SELECT p.id, p.seq, p.title, p.summary, p.question,
  CAST(COALESCE((SELECT SUM(length(a.data) + length(a.view)) FROM attachments a WHERE a.post_id = p.id), 0) AS BIGINT) AS characters
FROM posts p WHERE p.owner_id = sqlc.arg(owner_id) AND p.thread_id = sqlc.arg(thread_id) AND p.seq < sqlc.arg(before)
ORDER BY p.seq DESC LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: VersionAttachments :many
SELECT a.* FROM attachments a JOIN posts p ON p.id = a.post_id
WHERE p.owner_id = sqlc.arg(owner_id) AND p.thread_id = sqlc.arg(thread_id)
  AND p.seq >= sqlc.arg(oldest) AND p.seq < sqlc.arg(before)
ORDER BY p.seq DESC, a.idx;

-- name: CountVersions :one
SELECT COUNT(*) FROM posts
WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) AND seq <= sqlc.arg(seq) AND NOT question;

-- name: ListReplyFiles :many
SELECT kind, files FROM replies WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) ORDER BY seq;
