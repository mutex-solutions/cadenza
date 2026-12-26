-- What people do together on one artifact: where a question, a version or a
-- reply is, whoever's it is, and what an invited person attached.

-- name: QuestionPlace :one
SELECT owner_id, thread_id FROM questions WHERE id = sqlc.arg(id);

-- name: PostPlace :one
SELECT owner_id, thread_id FROM posts WHERE id = sqlc.arg(id);

-- name: ReplyPlace :one
SELECT owner_id, thread_id FROM replies WHERE id = sqlc.arg(id);

-- name: AttachedByPerson :many
-- The replies of an invited person that attached something.
SELECT DISTINCT r.id FROM replies r JOIN reply_grants g ON g.owner_id = r.owner_id AND g.reply_id = r.id
WHERE r.owner_id = sqlc.arg(owner_id) AND r.thread_id = sqlc.arg(thread_id) AND r.author_id = sqlc.arg(author_id)
ORDER BY r.id;

-- name: AttachedByOthers :many
-- The replies of everybody but the owner that attached something.
SELECT DISTINCT r.id FROM replies r JOIN reply_grants g ON g.owner_id = r.owner_id AND g.reply_id = r.id
WHERE r.owner_id = sqlc.arg(owner_id) AND r.thread_id = sqlc.arg(thread_id) AND r.author_id <> ''
ORDER BY r.id;

-- name: StopWaitingComments :exec
-- Keep the words on the artifact but remove the delivery address for good.
UPDATE replies SET session_id = ''
WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) AND author_id = sqlc.arg(author_id)
  AND delivered_at IS NULL AND kind IN ('note', 'comment', 'sketch');
