-- Questions sent with a post keep their place in it and what the agent said
-- about them; an answer can be a decision on a proposal or a skip; answers
-- sent together keep a receipt, so sending again stores nothing twice. Keep
-- in step with schema/sqlite/0043_questions.sql.
ALTER TABLE questions ADD COLUMN ordinal BIGINT NOT NULL DEFAULT 0;
ALTER TABLE questions ADD COLUMN details TEXT NOT NULL DEFAULT '';
CREATE INDEX questions_post ON questions (owner_id, post_id, ordinal);

ALTER TABLE replies ADD COLUMN decision TEXT NOT NULL DEFAULT '';
ALTER TABLE replies ADD COLUMN note TEXT NOT NULL DEFAULT '';
ALTER TABLE replies ADD COLUMN skipped BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE replies ADD COLUMN send_id TEXT NOT NULL DEFAULT '';

CREATE TABLE answer_receipts (
  owner_id    TEXT NOT NULL,
  send_id     TEXT NOT NULL,
  thread_id   TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  result      TEXT NOT NULL,
  created_at  BIGINT NOT NULL,
  PRIMARY KEY (owner_id, send_id)
);
CREATE INDEX answer_receipts_thread ON answer_receipts (owner_id, thread_id);
