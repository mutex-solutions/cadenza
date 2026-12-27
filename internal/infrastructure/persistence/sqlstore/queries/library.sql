-- name: CreateThread :exec
INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at, read_at, author,
  kind, unpublished, summary, client_id, client_name, title_words)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(session_id), sqlc.arg(machine_id), sqlc.arg(title), sqlc.arg(status),
  sqlc.arg(next_seq), sqlc.arg(created_at), sqlc.arg(updated_at), sqlc.arg(read_at), sqlc.arg(author), sqlc.arg(kind),
  sqlc.arg(unpublished), sqlc.arg(summary), sqlc.arg(client_id), sqlc.arg(client_name), sqlc.arg(title_words));

-- name: GetThread :one
SELECT * FROM threads WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: LockThread :execrows
-- Takes the thread's row lock until the transaction ends (a write to the
-- row, which both engines hold until commit), so a change read after it
-- and written back can't undo another change made meanwhile.
UPDATE threads SET next_seq = next_seq WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: LockAndGetThread :one
-- Like LockThread, but a caller that needs the row gets it under the same lock.
UPDATE threads SET next_seq = next_seq WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: UpdateThread :execrows
UPDATE threads SET session_id = sqlc.arg(session_id), title = sqlc.arg(title), title_words = sqlc.arg(title_words), status = sqlc.arg(status),
  next_seq = sqlc.arg(next_seq), updated_at = sqlc.arg(updated_at), read_at = sqlc.arg(read_at),
  unpublished = sqlc.arg(unpublished), summary = sqlc.arg(summary)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: LatestOpenThread :one
SELECT * FROM threads
WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND status <> 'archived'
ORDER BY updated_at DESC LIMIT 1;

-- name: GetThreadRow :one
SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at, t.read_at, t.author,
  t.kind, t.unpublished, t.summary, COALESCE(m.name, '') AS machine_name, COALESCE(s.agent, '') AS agent,
  t.post_count, t.open_questions
FROM threads t
LEFT JOIN machines m ON m.id = t.machine_id
LEFT JOIN agent_sessions s ON s.id = t.session_id
WHERE t.owner_id = sqlc.arg(owner_id) AND t.id = sqlc.arg(id);

-- name: ListThreadsAll :many
SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at, t.read_at, t.author,
  t.kind, t.unpublished, t.summary, COALESCE(m.name, '') AS machine_name, COALESCE(s.agent, '') AS agent,
  t.post_count, t.open_questions
FROM threads t
LEFT JOIN machines m ON m.id = t.machine_id
LEFT JOIN agent_sessions s ON s.id = t.session_id
WHERE t.owner_id = sqlc.arg(owner_id)
ORDER BY t.updated_at DESC
LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: ListThreadsPage :many
-- The agents' list: unpublished artifacts are left out here, as no agent
-- may see them, so a few of them at the top never cost a second page.
-- latest_version is the last post that is not only a question, 0 without one.
SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at, t.read_at, t.author,
  t.kind, t.unpublished, t.summary, COALESCE(m.name, '') AS machine_name, COALESCE(s.agent, '') AS agent,
  t.post_count, t.open_questions,
  CAST(CASE WHEN t.question_posts = 0 THEN t.next_seq - 1
    ELSE COALESCE((SELECT MAX(p.seq) FROM posts p WHERE p.thread_id = t.id AND NOT p.question), 0) END AS BIGINT) AS latest_version
FROM threads t
LEFT JOIN machines m ON m.id = t.machine_id
LEFT JOIN agent_sessions s ON s.id = t.session_id
WHERE t.owner_id = sqlc.arg(owner_id) AND NOT t.unpublished
ORDER BY t.updated_at DESC, t.id
LIMIT CAST(sqlc.arg(row_limit) AS BIGINT) OFFSET CAST(sqlc.arg(row_offset) AS BIGINT);

-- name: ListThreadsOpen :many
SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at, t.read_at, t.author,
  t.kind, t.unpublished, t.summary, COALESCE(m.name, '') AS machine_name, COALESCE(s.agent, '') AS agent,
  t.post_count, t.open_questions
FROM threads t
LEFT JOIN machines m ON m.id = t.machine_id
LEFT JOIN agent_sessions s ON s.id = t.session_id
WHERE t.owner_id = sqlc.arg(owner_id) AND t.status <> 'archived'
ORDER BY t.updated_at DESC
LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: ListThreadsOpenOnMachine :many
SELECT t.id, t.owner_id, t.session_id, t.machine_id, t.title, t.status, t.next_seq, t.created_at, t.updated_at, t.read_at, t.author,
  t.kind, t.unpublished, t.summary, COALESCE(m.name, '') AS machine_name, COALESCE(s.agent, '') AS agent,
  t.post_count, t.open_questions
FROM threads t
LEFT JOIN machines m ON m.id = t.machine_id
LEFT JOIN agent_sessions s ON s.id = t.session_id
WHERE t.owner_id = sqlc.arg(owner_id) AND t.machine_id = sqlc.arg(machine_id) AND t.status <> 'archived'
ORDER BY t.updated_at DESC
LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: CreatePost :exec
INSERT INTO posts (id, owner_id, thread_id, seq, title, lang, summary, summary_html, session_id, retry_id, created_at, question,
  base_seq, by_grant, by_agent, by_machine, restored_from, author_id, author_agent)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(thread_id), sqlc.arg(seq), sqlc.arg(title), sqlc.arg(lang), sqlc.arg(summary),
  sqlc.arg(summary_html), sqlc.arg(session_id), sqlc.arg(retry_id), sqlc.arg(created_at), sqlc.arg(question),
  sqlc.arg(base_seq), sqlc.arg(by_grant), sqlc.arg(by_agent), sqlc.arg(by_machine), sqlc.arg(restored_from), sqlc.arg(author_id), sqlc.arg(author_agent));

-- name: SetPostHTML :exec
UPDATE posts SET summary_html = sqlc.arg(summary_html) WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: LatestLanguage :one
SELECT lang FROM posts WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id)
  AND NOT question ORDER BY seq DESC LIMIT 1;

-- name: VersionsSeen :one
-- What a post is checked against: the artifact's latest version, the
-- session's own latest and the latest somebody else made. A post that is only
-- a question is no version of the content.
SELECT
  CAST(COALESCE(MAX(seq), 0) AS BIGINT) AS latest_seq,
  CAST(COALESCE(MAX(CASE WHEN session_id = sqlc.arg(session_id) THEN seq ELSE 0 END), 0) AS BIGINT) AS own_seq,
  CAST(COALESCE(MAX(CASE WHEN session_id = sqlc.arg(session_id) THEN 0 ELSE seq END), 0) AS BIGINT) AS others_seq
FROM posts WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) AND NOT question;

-- name: SetDrawingPNG :execrows
UPDATE attachments SET file=sqlc.arg(file) WHERE post_id=sqlc.arg(post_id) AND idx=0;

-- name: CreateAttachment :exec
INSERT INTO attachments (post_id, idx, template, version, data, view, file)
VALUES (sqlc.arg(post_id), sqlc.arg(idx), sqlc.arg(template), sqlc.arg(version), sqlc.arg(data), sqlc.arg(view), sqlc.arg(file));

-- name: GetPost :one
SELECT * FROM posts WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: GetPostByRetry :one
SELECT * FROM posts WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND retry_id = sqlc.arg(retry_id);

-- name: GetPostByRetryIDs :many
SELECT * FROM posts WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id)
  AND retry_id IN (CAST(sqlc.arg(current_id) AS TEXT), CAST(sqlc.arg(prior_id) AS TEXT), CAST(sqlc.arg(other_id) AS TEXT));

-- name: ListPosts :many
SELECT * FROM posts WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) ORDER BY seq;

-- name: LatestPost :one
SELECT * FROM posts WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) ORDER BY seq DESC LIMIT 1;

-- name: ListAttachments :many
SELECT a.* FROM attachments a JOIN posts p ON p.id = a.post_id
WHERE p.owner_id = sqlc.arg(owner_id) AND a.post_id = sqlc.arg(post_id) ORDER BY a.idx;

-- name: ListThreadAttachments :many
SELECT a.* FROM attachments a JOIN posts p ON p.id = a.post_id
WHERE p.owner_id = sqlc.arg(owner_id) AND p.thread_id = sqlc.arg(thread_id)
ORDER BY p.seq, a.idx;

-- name: CreateQuestion :exec
INSERT INTO questions (id, owner_id, thread_id, post_id, session_id, text, text_html, choices, waiting, notify_title,
  status, replaced_by, retry_id, created_at, closed_at, review, ordinal, details, by_grant)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(thread_id), sqlc.arg(post_id), sqlc.arg(session_id), sqlc.arg(text),
  sqlc.arg(text_html), sqlc.arg(choices), sqlc.arg(waiting), sqlc.arg(notify_title), sqlc.arg(status),
  sqlc.arg(replaced_by), sqlc.arg(retry_id), sqlc.arg(created_at), sqlc.narg(closed_at), sqlc.arg(review),
  sqlc.arg(ordinal), sqlc.arg(details), sqlc.arg(by_grant));

-- name: GetQuestion :one
SELECT * FROM questions WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: GetQuestionByRetry :one
SELECT * FROM questions WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND retry_id = sqlc.arg(retry_id);

-- name: CountOpenQuestionsOfSession :one
-- How many questions of one session wait for the owner.
SELECT COUNT(*) FROM questions WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND status = 'open';

-- name: LockQuestionThread :exec
-- Takes the row lock of a question's thread. Run before UpdateQuestion: the
-- open-questions trigger locks the thread after the question, while asking
-- locks the thread first; taking it first everywhere avoids a deadlock.
UPDATE threads SET open_questions = open_questions
WHERE threads.owner_id = sqlc.arg(owner_id)
  AND id = (SELECT q.thread_id FROM questions q WHERE q.owner_id = sqlc.arg(owner_id) AND q.id = sqlc.arg(question_id));

-- name: UpdateQuestion :execrows
UPDATE questions SET status = sqlc.arg(status), replaced_by = sqlc.arg(replaced_by), closed_at = sqlc.narg(closed_at), waiting = sqlc.arg(waiting)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: CloseQuestion :execrows
-- Closes a question only while it is still open, so two devices answering at
-- once, or an agent replacing it, can't overwrite an answer: the loser sees
-- zero rows.
UPDATE questions SET status = sqlc.arg(status), replaced_by = sqlc.arg(replaced_by), closed_at = sqlc.narg(closed_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND status = 'open';

-- name: ListQuestions :many
-- Version by version, each version's as ListPostQuestions orders them.
SELECT q.* FROM questions q LEFT JOIN posts p ON p.id = q.post_id
WHERE q.owner_id = sqlc.arg(owner_id) AND q.thread_id = sqlc.arg(thread_id)
ORDER BY COALESCE(p.seq, 0), q.post_id, CASE WHEN q.ordinal = 0 THEN 1 ELSE 0 END, q.ordinal, q.created_at, q.id;

-- name: OpenQuestionsBefore :many
-- The questions still open on the versions of a thread before one, reviews
-- left out, in the order of ListQuestions.
SELECT q.* FROM questions q JOIN posts p ON p.id = q.post_id AND p.owner_id = q.owner_id AND p.thread_id = q.thread_id
WHERE q.owner_id = sqlc.arg(owner_id) AND q.thread_id = sqlc.arg(thread_id) AND q.status = 'open' AND NOT q.review
  AND p.seq < sqlc.arg(seq)
ORDER BY p.seq, q.post_id, CASE WHEN q.ordinal = 0 THEN 1 ELSE 0 END, q.ordinal, q.created_at, q.id;

-- name: OpenReviewQuestions :many
SELECT * FROM questions WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id)
  AND status = 'open' AND review ORDER BY created_at, id;

-- name: CreateReply :exec
INSERT INTO replies (id, owner_id, thread_id, post_id, question_id, session_id, kind, choice, text, verdict, spot, files,
  extra, seq, created_at, delivered_at, agent_reply, agent_reply_at, artifacts, decision, note, skipped, send_id, author_id, author_agent)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(thread_id), sqlc.arg(post_id), sqlc.arg(question_id), sqlc.arg(session_id),
  sqlc.arg(kind), sqlc.arg(choice), sqlc.arg(text), sqlc.arg(verdict), sqlc.arg(spot), sqlc.arg(files), sqlc.arg(extra),
  sqlc.arg(seq), sqlc.arg(created_at), sqlc.narg(delivered_at), sqlc.arg(agent_reply), sqlc.narg(agent_reply_at),
  sqlc.arg(artifacts), sqlc.arg(decision), sqlc.arg(note), sqlc.arg(skipped), sqlc.arg(send_id), sqlc.arg(author_id), sqlc.arg(author_agent));

-- name: GetReply :one
SELECT * FROM replies WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: SetAgentReply :execrows
UPDATE replies SET agent_reply = sqlc.arg(agent_reply), agent_reply_at = sqlc.narg(agent_reply_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: ListReplies :many
SELECT * FROM replies WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) ORDER BY seq, created_at, id;

-- name: PickedUpReplies :many
-- The latest replies of an artifact their agent picked up, the latest first,
-- each with the question it answers and the agent and computer it was for.
-- With a before_id only those before that reply, which the three before_
-- values name.
SELECT sqlc.embed(r), CAST(COALESCE(q.text, '') AS TEXT) AS question_text, CAST(COALESCE(q.details, '') AS TEXT) AS question_details,
  CAST(q.id IS NOT NULL AS BOOLEAN) AS asked, CAST(COALESCE(s.agent, '') AS TEXT) AS for_agent,
  CAST(COALESCE(m.name, '') AS TEXT) AS for_machine
FROM replies r
LEFT JOIN questions q ON q.id = r.question_id AND q.owner_id = r.owner_id
LEFT JOIN agent_sessions s ON s.id = r.session_id AND s.owner_id = r.owner_id
LEFT JOIN machines m ON m.id = s.machine_id AND m.owner_id = s.owner_id
WHERE r.owner_id = sqlc.arg(owner_id) AND r.thread_id = sqlc.arg(thread_id) AND r.delivered_at IS NOT NULL
  AND (CAST(sqlc.arg(before_id) AS TEXT) = ''
    OR r.seq < CAST(sqlc.arg(before_seq) AS BIGINT)
    OR (r.seq = CAST(sqlc.arg(before_seq) AS BIGINT) AND r.created_at < CAST(sqlc.arg(before_at) AS BIGINT))
    OR (r.seq = CAST(sqlc.arg(before_seq) AS BIGINT) AND r.created_at = CAST(sqlc.arg(before_at) AS BIGINT) AND r.id < CAST(sqlc.arg(before_id) AS TEXT)))
ORDER BY r.seq DESC, r.created_at DESC, r.id DESC
LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: ThreadSessions :many
SELECT s.id, s.agent, s.last_used_at, s.revoked_at, COALESCE(m.name, '') AS machine_name
FROM agent_sessions s
LEFT JOIN machines m ON m.id = s.machine_id
WHERE s.owner_id = sqlc.arg(owner_id) AND s.id IN (
  SELECT q.session_id FROM questions q WHERE q.owner_id = sqlc.arg(owner_id) AND q.thread_id = sqlc.arg(thread_id)
  UNION
  SELECT p.session_id FROM replies p WHERE p.owner_id = sqlc.arg(owner_id) AND p.thread_id = sqlc.arg(thread_id)
  UNION
  SELECT v.session_id FROM posts v WHERE v.owner_id = sqlc.arg(owner_id) AND v.thread_id = sqlc.arg(thread_id));

-- name: AnswerFor :one
SELECT * FROM replies WHERE owner_id = sqlc.arg(owner_id) AND question_id = sqlc.arg(question_id) AND kind = 'answer'
ORDER BY seq DESC LIMIT 1;

-- name: WaitedAnswer :one
-- AnswerFor with what a wait asks about it, so a waiting agent's call reads
-- once: which answer was the first, and whether the session it is for made the
-- artifact and is live, as in SessionLiveSince.
SELECT sqlc.embed(r),
  CAST((SELECT MIN(f.seq) FROM replies f WHERE f.owner_id = r.owner_id AND f.question_id = r.question_id AND f.kind = 'answer') AS BIGINT) AS first_seq,
  CAST((SELECT COUNT(*) FROM threads t WHERE t.id = r.thread_id AND t.owner_id = r.owner_id AND t.session_id = r.session_id AND t.author <> 'owner') AS BIGINT) AS made,
  CAST((SELECT COUNT(*) FROM agent_sessions s JOIN machines m ON m.owner_id = s.owner_id AND m.id = s.machine_id
    WHERE s.id = r.session_id AND s.owner_id = r.owner_id AND s.revoked_at IS NULL AND m.removed_at IS NULL AND s.last_used_at > sqlc.arg(used_since)) AS BIGINT) AS live
FROM replies r WHERE r.owner_id = sqlc.arg(owner_id) AND r.question_id = sqlc.arg(question_id) AND r.kind = 'answer'
ORDER BY r.seq DESC LIMIT 1;

-- name: AnswerBefore :one
SELECT * FROM replies WHERE owner_id = sqlc.arg(owner_id) AND question_id = sqlc.arg(question_id) AND kind = 'answer'
  AND seq < sqlc.arg(before_seq)
ORDER BY seq DESC LIMIT 1;

-- name: Undelivered :many
SELECT * FROM replies
WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND seq > sqlc.arg(after_seq) AND delivered_at IS NULL
ORDER BY seq, created_at, id
LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: MarkDelivered :execrows
UPDATE replies SET delivered_at = sqlc.arg(delivered_at)
WHERE owner_id = sqlc.arg(owner_id) AND session_id = sqlc.arg(session_id) AND seq <= sqlc.arg(up_to) AND delivered_at IS NULL;

-- name: GetCursor :one
SELECT acked_seq FROM session_cursors WHERE session_id = sqlc.arg(session_id);

-- name: SetCursor :exec
INSERT INTO session_cursors (session_id, acked_seq) VALUES (sqlc.arg(session_id), sqlc.arg(acked_seq))
ON CONFLICT (session_id) DO UPDATE SET acked_seq = excluded.acked_seq;
