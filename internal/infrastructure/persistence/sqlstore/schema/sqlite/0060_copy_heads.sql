-- What the library reads of each copy: what its row shows, and what decides
-- which copy of an original is shown. A copy's content is a whole artifact;
-- without this table a search opened the content of every copy a person was
-- sent. The database keeps the rows, whoever writes a copy.
-- Keep in step with schema/postgres/0060_copy_heads.sql.
CREATE TABLE copy_heads (
  copy_id     TEXT PRIMARY KEY,
  owner_id    TEXT NOT NULL,
  key_id      TEXT NOT NULL,
  slug        TEXT NOT NULL,
  -- The original: where it is, which artifact, and the version sent.
  source      TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  version     BIGINT NOT NULL,
  -- From the content.
  title       TEXT NOT NULL,
  kind        TEXT NOT NULL,
  posts       BIGINT NOT NULL,
  created_at  BIGINT NOT NULL,
  updated_at  BIGINT NOT NULL,
  removed_at  BIGINT
);
-- Finds the other copies of an original.
CREATE INDEX copy_heads_original ON copy_heads (artifact_id, owner_id);

-- The one place that says how a head is made from a copy.
CREATE VIEW copy_heads_made AS
SELECT id AS copy_id, owner_id, key_id, slug,
  COALESCE(CASE WHEN json_valid(origin) THEN json_extract(origin, '$.source') END, '') AS source,
  COALESCE(CASE WHEN json_valid(origin) THEN json_extract(origin, '$.artifact_id') END, '') AS artifact_id,
  CAST(COALESCE(CASE WHEN json_valid(origin) THEN json_extract(origin, '$.version') END, 0) AS BIGINT) AS version,
  COALESCE(CASE WHEN json_valid(content) THEN json_extract(content, '$.title') END, '') AS title,
  COALESCE(CASE WHEN json_valid(content) THEN json_extract(content, '$.kind') END, '') AS kind,
  CAST(COALESCE(CASE WHEN json_valid(content) THEN json_extract(content, '$.version') END, 0) AS BIGINT) AS posts,
  created_at, updated_at, removed_at
FROM copies;

CREATE TRIGGER copy_heads_new AFTER INSERT ON copies BEGIN
  INSERT INTO copy_heads (copy_id, owner_id, key_id, slug, source, artifact_id, version, title, kind, posts,
    created_at, updated_at, removed_at)
  SELECT copy_id, owner_id, key_id, slug, source, artifact_id, version, title, kind, posts,
    created_at, updated_at, removed_at FROM copy_heads_made WHERE copy_id = NEW.id;
END;
CREATE TRIGGER copy_heads_changed AFTER UPDATE ON copies BEGIN
  DELETE FROM copy_heads WHERE copy_id = OLD.id;
  INSERT INTO copy_heads (copy_id, owner_id, key_id, slug, source, artifact_id, version, title, kind, posts,
    created_at, updated_at, removed_at)
  SELECT copy_id, owner_id, key_id, slug, source, artifact_id, version, title, kind, posts,
    created_at, updated_at, removed_at FROM copy_heads_made WHERE copy_id = NEW.id;
END;
CREATE TRIGGER copy_heads_gone AFTER DELETE ON copies BEGIN
  DELETE FROM copy_heads WHERE copy_id = OLD.id;
END;

INSERT INTO copy_heads (copy_id, owner_id, key_id, slug, source, artifact_id, version, title, kind, posts,
    created_at, updated_at, removed_at)
SELECT copy_id, owner_id, key_id, slug, source, artifact_id, version, title, kind, posts,
    created_at, updated_at, removed_at FROM copy_heads_made;
