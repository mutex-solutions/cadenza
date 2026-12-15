-- Deletion and retention (ADR-0017, build step 4e). Keep in step with
-- schema/postgres/0009_retention.sql.

-- How long the owner keeps archived artifacts; 0 keeps them for good.
CREATE TABLE retention_settings (
  owner_id      TEXT PRIMARY KEY,
  archived_days BIGINT NOT NULL,
  updated_at    BIGINT NOT NULL
);

-- The sweep finds archived artifacts past retention by status and age.
CREATE INDEX threads_owner_status_updated ON threads (owner_id, status, updated_at);

-- The purge walks a deleted artifact's rows by artifact.
CREATE INDEX posts_thread ON posts (thread_id);
CREATE INDEX artifact_files_thread ON artifact_files (thread_id);
CREATE INDEX notifications_thread ON notifications (thread_id);
