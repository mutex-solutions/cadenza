-- Undoing a delete: what is kept of a deleted artifact, and putting it back.

-- name: LockDeletedArtifact :execrows
-- Takes the deleted mark's row lock until the transaction ends. Restoring and
-- purging both take it first, so only one of them happens.
UPDATE deleted_artifacts SET kind = kind WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: ClaimPurge :execrows
-- LockDeletedArtifact for the purge, only while the delete is still due.
UPDATE deleted_artifacts SET kind = kind
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND deleted_at <= sqlc.arg(before);

-- name: GetDeletedArtifact :one
SELECT * FROM deleted_artifacts WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: GetStar :one
SELECT created_at FROM stars WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: GrantReplies :many
SELECT reply_id FROM reply_grants WHERE owner_id = sqlc.arg(owner_id) AND grant_id = sqlc.arg(grant_id) ORDER BY reply_id;

-- name: LockReply :execrows
-- Taking a reply back deletes it, so it waits for this transaction. A reply of
-- an invited person opens nothing any more once they were out, also when they
-- came back since, or may only view now.
UPDATE replies SET kind = kind WHERE replies.owner_id = sqlc.arg(owner_id) AND replies.id = sqlc.arg(id)
  AND (replies.author_id = '' OR EXISTS (SELECT 1 FROM share_people p
    WHERE p.artifact_id = replies.thread_id AND p.person_id = replies.author_id AND p.owner_id = replies.owner_id AND p.state = 'in'
      AND p.role = 'edit' AND p.accepted_at <= replies.created_at));

-- name: LockThreadQuestions :exec
-- Removing a machine closes questions of deleted artifacts too; the counts
-- RestoreThread reads next must not miss one closing now.
UPDATE questions SET retry_id = retry_id WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id);

-- name: RestoreThread :exec
-- The triggers count changes only while the row is there, so the counts, and
-- whether it is hidden from agents, are made again from what the artifact has now.
INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at, read_at, author,
  kind, unpublished, summary, client_id, client_name, title_words, block_names, block_words,
  post_count, question_posts, open_questions, agents_hidden)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(session_id), sqlc.arg(machine_id), sqlc.arg(title), sqlc.arg(status),
  sqlc.arg(next_seq), sqlc.arg(created_at), sqlc.arg(updated_at), sqlc.arg(read_at), sqlc.arg(author), sqlc.arg(kind),
  sqlc.arg(unpublished), sqlc.arg(summary), sqlc.arg(client_id), sqlc.arg(client_name), sqlc.arg(title_words),
  sqlc.arg(block_names), sqlc.arg(block_words),
  (SELECT COUNT(*) FROM posts p WHERE p.owner_id = sqlc.arg(owner_id) AND p.thread_id = sqlc.arg(id)),
  (SELECT COUNT(*) FROM posts p WHERE p.owner_id = sqlc.arg(owner_id) AND p.thread_id = sqlc.arg(id) AND p.question),
  (SELECT COUNT(*) FROM questions q WHERE q.owner_id = sqlc.arg(owner_id) AND q.thread_id = sqlc.arg(id) AND q.status = 'open'),
  EXISTS (SELECT 1 FROM artifact_access a WHERE a.owner_id = sqlc.arg(owner_id) AND a.artifact_id = sqlc.arg(id) AND a.hidden <> 0 AND a.rule <> 'agents'));
