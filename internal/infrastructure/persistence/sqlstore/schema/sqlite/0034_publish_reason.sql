-- An agent may say why it asks to publish or send: its own words, which
-- nothing checks. Requests made before have none. Keep in step with
-- schema/postgres/0034_publish_reason.sql.
ALTER TABLE publish_requests ADD COLUMN reason TEXT NOT NULL DEFAULT '';
