-- A draft's id belongs to its account: two accounts can have the same one.
-- Keep in step with schema/postgres/0064_draft_owner_key.sql.
CREATE TABLE drafts_new (
  id            TEXT NOT NULL,
  owner_id      TEXT NOT NULL,
  artifact_id   TEXT NOT NULL,
  title         TEXT NOT NULL,
  body          TEXT NOT NULL,
  files         TEXT NOT NULL,
  created_at    BIGINT NOT NULL,
  updated_at    BIGINT NOT NULL,
  revision      BIGINT NOT NULL DEFAULT 1,
  client_id     TEXT NOT NULL DEFAULT '',
  client_name   TEXT NOT NULL DEFAULT '',
  base_version  BIGINT NOT NULL DEFAULT 0,
  live          BOOLEAN NOT NULL DEFAULT FALSE,
  kept_revision BIGINT NOT NULL DEFAULT 0,
  only_owner    BOOLEAN NOT NULL DEFAULT FALSE,
  PRIMARY KEY (owner_id, id)
);
INSERT INTO drafts_new (id, owner_id, artifact_id, title, body, files, created_at, updated_at, revision, client_id, client_name,
    base_version, live, kept_revision, only_owner)
  SELECT id, owner_id, artifact_id, title, body, files, created_at, updated_at, revision, client_id, client_name,
    base_version, live, kept_revision, only_owner FROM drafts;
DROP TABLE drafts;
ALTER TABLE drafts_new RENAME TO drafts;
CREATE INDEX drafts_owner ON drafts (owner_id, updated_at);
CREATE UNIQUE INDEX drafts_artifact ON drafts (owner_id, artifact_id) WHERE artifact_id <> '';
