-- What the library reads of each copy: what its row shows, and what decides
-- which copy of an original is shown. A copy's content is a whole artifact;
-- without this table a search opened the content of every copy a person was
-- sent. The database keeps the rows, whoever writes a copy.
-- Keep in step with schema/sqlite/0060_copy_heads.sql.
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

-- A text that is not JSON has no fields.
CREATE FUNCTION copy_json(body TEXT) RETURNS jsonb LANGUAGE plpgsql AS $$
BEGIN
  RETURN body::jsonb;
EXCEPTION WHEN data_exception THEN
  RETURN '{}'::jsonb;
END $$;

-- The one place that says how a head is made from a copy.
CREATE FUNCTION copy_heads_make(c copies) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
  origin  jsonb := copy_json(c.origin);
  content jsonb := copy_json(c.content);
BEGIN
  INSERT INTO copy_heads (copy_id, owner_id, key_id, slug, source, artifact_id, version, title, kind, posts,
    created_at, updated_at, removed_at)
  VALUES (c.id, c.owner_id, c.key_id, c.slug, COALESCE(origin ->> 'source', ''), COALESCE(origin ->> 'artifact_id', ''),
    COALESCE(CAST(NULLIF(origin ->> 'version', '') AS BIGINT), 0), COALESCE(content ->> 'title', ''),
    COALESCE(content ->> 'kind', ''), COALESCE(CAST(NULLIF(content ->> 'version', '') AS BIGINT), 0),
    c.created_at, c.updated_at, c.removed_at)
  ON CONFLICT (copy_id) DO UPDATE SET owner_id = EXCLUDED.owner_id, key_id = EXCLUDED.key_id, slug = EXCLUDED.slug,
    source = EXCLUDED.source, artifact_id = EXCLUDED.artifact_id, version = EXCLUDED.version, title = EXCLUDED.title,
    kind = EXCLUDED.kind, posts = EXCLUDED.posts, created_at = EXCLUDED.created_at,
    updated_at = EXCLUDED.updated_at, removed_at = EXCLUDED.removed_at;
END $$;

CREATE FUNCTION copy_heads_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    DELETE FROM copy_heads WHERE copy_id = OLD.id;
  ELSE
    PERFORM copy_heads_make(NEW);
  END IF;
  RETURN NULL;
END $$;
CREATE TRIGGER copy_heads_changed AFTER INSERT OR UPDATE OR DELETE ON copies
FOR EACH ROW EXECUTE FUNCTION copy_heads_changed();

SELECT copy_heads_make(c) FROM copies c;
