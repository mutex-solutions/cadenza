-- Questions are found by their id, their artifact, their post or their
-- session. An index that starts with the owner matched every one of those
-- reads and then visited all of the owner's questions, so the index by post
-- no longer starts with it; and the questions of a session that still wait
-- are counted from an index of their own. Keep in step with
-- schema/postgres/0056_read_indexes.sql.
DROP INDEX questions_post;
CREATE INDEX questions_post ON questions (post_id, ordinal);
CREATE INDEX questions_open_session ON questions (session_id) WHERE status = 'open';
-- The live sessions of one owner, by last use: who reads and who can edit an
-- artifact was counted by going through every live session on the server.
CREATE INDEX agent_sessions_used ON agent_sessions (owner_id, last_used_at) WHERE revoked_at IS NULL;
-- The replies of an artifact nobody picked up yet: an agent's empty inbox asks
-- whether one waits for another session.
CREATE INDEX replies_unread ON replies (thread_id, session_id) WHERE delivered_at IS NULL;
