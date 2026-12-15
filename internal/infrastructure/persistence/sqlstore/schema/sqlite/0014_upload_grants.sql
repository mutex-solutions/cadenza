-- Uploads handed to an owner (security round 1). A file whose bytes are
-- already stored for another account becomes this owner's only after this
-- owner was handed an upload of it and the store checked the bytes: knowing
-- a hash claims nothing. Keep in step with schema/postgres/0014_upload_grants.sql.
CREATE TABLE upload_grants (
  owner_id   TEXT NOT NULL,
  sha256     TEXT NOT NULL,
  size       BIGINT NOT NULL,
  created_at BIGINT NOT NULL,
  PRIMARY KEY (owner_id, sha256)
);
