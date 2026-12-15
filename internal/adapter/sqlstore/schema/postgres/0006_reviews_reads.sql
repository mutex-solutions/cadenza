-- Reviews and what agents read (build step 3). Keep in step with
-- schema/sqlite/0006_reviews_reads.sql.

-- A review question asks for the owner's OK and is answered with a verdict
-- (cadenza post --review, cadenza ask --review; R32).
ALTER TABLE questions ADD COLUMN review BOOLEAN NOT NULL DEFAULT FALSE;

-- The latest version of each artifact an agent session opened or was told
-- about, so `cadenza inbox` reports newer versions once (R19).
CREATE TABLE artifact_reads (
  owner_id    TEXT NOT NULL,
  session_id  TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  version     BIGINT NOT NULL,
  updated_at  BIGINT NOT NULL,
  PRIMARY KEY (session_id, artifact_id)
);
