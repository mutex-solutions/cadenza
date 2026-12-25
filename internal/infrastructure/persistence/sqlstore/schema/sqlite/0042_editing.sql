-- Agents the owner allows can edit an artifact: a session's grant may give
-- editing, a request says what it asks for, and each version says who made
-- it and from which version. Keep in step with
-- schema/postgres/0042_editing.sql.
ALTER TABLE grants ADD COLUMN can_edit BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE access_requests ADD COLUMN wants TEXT NOT NULL DEFAULT 'read';
-- base_seq: the version the post was made from, 0 when not said. by_grant:
-- made by a session the owner let edit, not by the one that holds the
-- artifact. by_agent and by_machine: their names at that time.
ALTER TABLE posts ADD COLUMN base_seq BIGINT NOT NULL DEFAULT 0;
ALTER TABLE posts ADD COLUMN by_grant BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE posts ADD COLUMN by_agent TEXT NOT NULL DEFAULT '';
ALTER TABLE posts ADD COLUMN by_machine TEXT NOT NULL DEFAULT '';
-- by_grant on a question: asked by a session the owner let edit.
ALTER TABLE questions ADD COLUMN by_grant BOOLEAN NOT NULL DEFAULT FALSE;
