-- A publish or send request remembers the version (post number) it stands
-- for, so Allow sends the one the owner saw. Requests made before have 0:
-- the version is read when they are answered. Keep in step with
-- schema/postgres/0039_publish_request_version.sql.
ALTER TABLE publish_requests ADD COLUMN version BIGINT NOT NULL DEFAULT 0;
