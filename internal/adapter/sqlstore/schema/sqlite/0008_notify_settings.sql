-- Notification settings, quiet hours and one notification per event (build
-- step 4d, ADR-0016). Keep in step with schema/postgres/0008_notify_settings.sql.

-- What each owner chose to be told about, as JSON (spec.NotificationSettings).
CREATE TABLE notify_settings (
  owner_id   TEXT PRIMARY KEY,
  settings   TEXT NOT NULL,
  updated_at BIGINT NOT NULL
);

-- Events already handled, so an event delivered twice notifies once.
CREATE TABLE notified_events (
  owner_id   TEXT NOT NULL,
  event_seq  BIGINT NOT NULL,
  created_at BIGINT NOT NULL,
  PRIMARY KEY (owner_id, event_seq)
);

-- The notification's kind (spec.Notify*). Notifications held back by quiet
-- hours are logged with status 'held' and no device, then 'summarized'.
ALTER TABLE notifications ADD COLUMN kind TEXT NOT NULL DEFAULT '';
CREATE INDEX notifications_status ON notifications (status, owner_id);
