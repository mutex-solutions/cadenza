-- name: ListPostQuestions :many
-- The questions about one version, those sent with it first, in the order
-- the agent gave them.
SELECT * FROM questions WHERE owner_id = sqlc.arg(owner_id) AND post_id = sqlc.arg(post_id)
ORDER BY CASE WHEN ordinal = 0 THEN 1 ELSE 0 END, ordinal, created_at, id;

-- name: CreateAnswerReceipt :exec
INSERT INTO answer_receipts (owner_id, send_id, thread_id, fingerprint, result, created_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(send_id), sqlc.arg(thread_id), sqlc.arg(fingerprint), sqlc.arg(result), sqlc.arg(created_at));

-- name: GetAnswerReceipt :one
SELECT * FROM answer_receipts WHERE owner_id = sqlc.arg(owner_id) AND send_id = sqlc.arg(send_id);

-- name: PurgeAnswerReceipts :exec
DELETE FROM answer_receipts WHERE thread_id = sqlc.arg(thread_id) AND owner_id = sqlc.arg(owner_id);

-- name: AskedSince :many
-- The sessions of one agent on one computer that asked something after since
-- and didn't take it back, with when each last did.
SELECT s.id, s.cwd, s.repo, s.created_at, CAST(MAX(q.created_at) AS BIGINT) AS asked_at
FROM agent_sessions s JOIN questions q ON q.session_id = s.id AND q.owner_id = s.owner_id
WHERE s.owner_id = sqlc.arg(owner_id) AND s.machine_id = sqlc.arg(machine_id) AND s.agent = sqlc.arg(agent)
  AND q.status <> 'withdrawn' AND q.created_at > sqlc.arg(since)
GROUP BY s.id, s.cwd, s.repo, s.created_at
ORDER BY s.created_at, s.id;
