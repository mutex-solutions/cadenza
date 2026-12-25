-- The replies nobody picked up, by the session they are for: an agent's
-- empty inbox asks whether one waits for another of its sessions, in an
-- artifact that session made or was let edit. The index by artifact that
-- answered it for the maker only is no longer read. Keep in step with
-- schema/postgres/0057_replies_waiting.sql.
DROP INDEX replies_unread;
CREATE INDEX replies_waiting ON replies (owner_id, session_id, thread_id, created_at, delivered_at) WHERE delivered_at IS NULL;
