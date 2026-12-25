-- One grant per upload, not per file, so that two uploads of the same file at
-- the same moment don't end each other. session_id is the agent session it was
-- handed to, '' for the owner. Keep in step with
-- schema/postgres/0058_upload_slots.sql.
CREATE TABLE upload_grants_new (
  owner_id   TEXT NOT NULL,
  sha256     TEXT NOT NULL,
  upload_id  TEXT NOT NULL,
  session_id TEXT NOT NULL DEFAULT '',
  size       BIGINT NOT NULL,
  created_at BIGINT NOT NULL,
  PRIMARY KEY (owner_id, sha256, upload_id)
);
INSERT INTO upload_grants_new (owner_id, sha256, upload_id, size, created_at)
  SELECT owner_id, sha256, upload_id, size, created_at FROM upload_grants;
DROP TABLE upload_grants;
ALTER TABLE upload_grants_new RENAME TO upload_grants;
