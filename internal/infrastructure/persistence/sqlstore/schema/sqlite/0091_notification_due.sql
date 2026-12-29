-- When a notification was due, which is earlier than when it was sent if the
-- account's queue was behind: the pause after it goes by this. 0 when nobody
-- knows, as for those from before, and then it goes by created_at.
-- Keep in step with schema/postgres/0091_notification_due.sql.
ALTER TABLE notifications ADD COLUMN due_at BIGINT NOT NULL DEFAULT 0;
