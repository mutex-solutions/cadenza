-- name: ListPostQuestions :many
-- The questions about one version, those sent with it first, in the order
-- the agent gave them.
SELECT * FROM questions WHERE owner_id = sqlc.arg(owner_id) AND post_id = sqlc.arg(post_id)
ORDER BY CASE WHEN ordinal = 0 THEN 1 ELSE 0 END, ordinal, created_at, id;

-- name: CreateAnswerReceipt :exec
INSERT INTO answer_receipts (owner_id, author_id, send_id, thread_id, fingerprint, result, created_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(author_id), sqlc.arg(send_id), sqlc.arg(thread_id), sqlc.arg(fingerprint), sqlc.arg(result),
  sqlc.arg(created_at));

-- name: GetAnswerReceipt :one
-- One author's send: another's may have the same id. The owner's has author ''.
SELECT * FROM answer_receipts WHERE owner_id = sqlc.arg(owner_id) AND author_id = sqlc.arg(author_id) AND send_id = sqlc.arg(send_id);

-- name: PurgeAnswerReceipts :exec
DELETE FROM answer_receipts WHERE thread_id = sqlc.arg(thread_id) AND owner_id = sqlc.arg(owner_id);
