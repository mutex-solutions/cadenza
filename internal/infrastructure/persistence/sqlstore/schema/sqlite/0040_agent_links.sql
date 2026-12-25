-- Agents publish what they can open. A copy knows the computer of the agent
-- that made it, and whether the owner chose if it keeps up to date: for older
-- copies nobody knows any more, so agents leave their setting alone.
-- publish_notice waits on every source where agents could publish before, so
-- the owner hears once that this now covers all they can read. A received
-- copy no longer says which agent sent it. Keep in step with
-- schema/postgres/0040_agent_links.sql.
ALTER TABLE sent_copies ADD COLUMN machine_id TEXT NOT NULL DEFAULT '';
ALTER TABLE sent_copies ADD COLUMN sync_set BIGINT NOT NULL DEFAULT 0;
UPDATE sent_copies SET sync_set = 1;
ALTER TABLE share_hosts ADD COLUMN publish_notice BIGINT NOT NULL DEFAULT 0;
UPDATE share_hosts SET publish_notice = 1 WHERE agents_may_publish = 1 AND publishes = 1;
UPDATE copies SET sent_by = '' WHERE sent_by <> '';
