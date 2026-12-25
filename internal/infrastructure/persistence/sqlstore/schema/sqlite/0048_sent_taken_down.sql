-- Whether the source that holds a public copy said an admin took it down,
-- as of its last answer. Keep in step with schema/postgres/0048_sent_taken_down.sql.
ALTER TABLE sent_copies ADD COLUMN taken_down BIGINT NOT NULL DEFAULT 0;
