-- Agents may archive work. Keep in step with
-- schema/postgres/0046_agent_archive.sql.

-- Which agent archived an artifact, and when. The row goes when the owner
-- brings the artifact back or archives it themselves; it stays while the
-- artifact is deleted, so undoing the delete keeps it.
CREATE TABLE agent_archives (
  owner_id    TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  agent       TEXT NOT NULL,
  archived_at BIGINT NOT NULL,
  was_status  TEXT NOT NULL,            -- what it goes back to
  seen_at     BIGINT NOT NULL DEFAULT 0, -- 0: the owner hasn't seen it in Archived
  PRIMARY KEY (owner_id, artifact_id)
);

-- Where the owner has words they haven't sent, by phone or browser. Only
-- that they exist: the words never leave the device.
CREATE TABLE unsent_marks (
  owner_id    TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  client_id   TEXT NOT NULL,
  marked_at   BIGINT NOT NULL,
  PRIMARY KEY (owner_id, artifact_id, client_id)
);

ALTER TABLE retention_settings ADD COLUMN agents_archive_others BOOLEAN NOT NULL DEFAULT FALSE;
