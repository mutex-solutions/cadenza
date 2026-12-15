-- The owner's uploads and canvases (ADR-0002): threads whose author is the
-- owner, with drafts beside them, and access given by attaching one to a
-- reply (R16). Keep in step with schema/postgres/0006_owner_artifacts.sql.

-- What the artifact is: an agent's post, or the owner's upload or canvas.
ALTER TABLE threads ADD COLUMN kind TEXT NOT NULL DEFAULT 'post';
-- The owner took the artifact back: agents see nothing of it until it is
-- published again.
ALTER TABLE threads ADD COLUMN unpublished BOOLEAN NOT NULL DEFAULT FALSE;

-- Canvas drafts: private to the owner, never read by an agent call. A draft
-- of a canvas not published yet has no artifact; a published canvas has at
-- most one draft.
CREATE TABLE drafts (
  id          TEXT PRIMARY KEY,
  owner_id    TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  title       TEXT NOT NULL,
  body        TEXT NOT NULL,
  files       TEXT NOT NULL,
  created_at  BIGINT NOT NULL,
  updated_at  BIGINT NOT NULL
);
CREATE INDEX drafts_owner ON drafts (owner_id, updated_at);
CREATE UNIQUE INDEX drafts_artifact ON drafts (owner_id, artifact_id) WHERE artifact_id <> '';

-- Deleted artifacts. Deleting removes the artifact's threads row, so no
-- read has to filter it out (and SQLite's search trigger drops its words);
-- its posts, replies and files stay until deletion and retention removes
-- them after the grace period (ADR-0017), starting from this list.
CREATE TABLE deleted_artifacts (
  owner_id    TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  kind        TEXT NOT NULL,
  deleted_at  BIGINT NOT NULL,
  PRIMARY KEY (owner_id, artifact_id)
);
CREATE INDEX deleted_artifacts_at ON deleted_artifacts (deleted_at);

-- The owner's artifacts attached to a reply, as a JSON list of ids.
ALTER TABLE replies ADD COLUMN artifacts TEXT NOT NULL DEFAULT '';
-- The reply a grant came from, for grants given by attaching (origin reply).
ALTER TABLE grants ADD COLUMN reply_id TEXT NOT NULL DEFAULT '';
