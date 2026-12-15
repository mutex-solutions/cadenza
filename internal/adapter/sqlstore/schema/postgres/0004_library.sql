-- The library in pages (ADR-0010): stars, the index the pages walk, and
-- search over titles and block names. Keep in step with
-- schema/sqlite/0004_library.sql.

-- Your marks on artifacts to find them again (R83), one row per starred
-- artifact. Starring never changes the artifact, so it never moves in the list.
CREATE TABLE stars (
  owner_id    TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  created_at  BIGINT NOT NULL,
  PRIMARY KEY (owner_id, artifact_id)
);

-- Pages walk the library newest change first with a (updated_at, id)
-- cursor; the id breaks ties so no row is skipped or repeated.
CREATE INDEX threads_owner_page ON threads (owner_id, updated_at, id);
DROP INDEX threads_owner_updated;

-- The names of the blocks each thread's posts used: template names, slot
-- names and file names, each set once. Search reads them with the title.
ALTER TABLE threads ADD COLUMN block_names TEXT NOT NULL DEFAULT '';

-- What one attachment adds to block_names. Data and file are JSON written by
-- the server; a value that is not valid JSON adds nothing instead of failing.
CREATE FUNCTION attachment_names(template TEXT, data TEXT, file TEXT) RETURNS TEXT LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
  keys TEXT := '';
  name TEXT := '';
BEGIN
  -- Only a value that is there pays for the exception block's subtransaction.
  IF data <> '' THEN
    BEGIN
      IF json_typeof(data::json) = 'object' THEN
        SELECT COALESCE(string_agg(k, ' '), '') INTO keys FROM json_object_keys(data::json) AS k;
      END IF;
    EXCEPTION WHEN invalid_text_representation THEN
      keys := '';
    END;
  END IF;
  IF file <> '' THEN
    BEGIN
      IF json_typeof(file::json) = 'object' THEN
        name := COALESCE(file::json ->> 'name', '');
      END IF;
    EXCEPTION WHEN invalid_text_representation THEN
      name := '';
    END;
  END IF;
  RETURN btrim(template || ' ' || keys || ' ' || name);
END $$;

-- Back-fill, each set of names once, in the order the posts first used them.
UPDATE threads SET block_names = COALESCE((
  SELECT left(string_agg(n.names, ' ' ORDER BY n.first_use), 2000)
  FROM (SELECT attachment_names(a.template, a.data, a.file) AS names, MIN(p.seq * 1000 + a.idx) AS first_use
        FROM attachments a JOIN posts p ON p.id = a.post_id WHERE p.thread_id = threads.id
        GROUP BY 1) n
  WHERE n.names <> ''
), '');

-- Each attachment adds its names unless the thread has them already; the
-- list stops growing at 2,000 characters.
CREATE FUNCTION threads_add_block_names() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  names TEXT := attachment_names(NEW.template, NEW.data, NEW.file);
BEGIN
  IF names <> '' THEN
    UPDATE threads SET block_names = left(btrim(block_names || ' ' || names), 2000)
    WHERE id = (SELECT p.thread_id FROM posts p WHERE p.id = NEW.post_id)
      AND position(' ' || names || ' ' IN ' ' || block_names || ' ') = 0;
  END IF;
  RETURN NULL;
END $$;

CREATE TRIGGER attachments_block_names AFTER INSERT ON attachments
FOR EACH ROW EXECUTE FUNCTION threads_add_block_names();

-- Full-text search over titles and block names. Words are split on anything
-- that is not a letter or digit, like SQLite's unicode61 tokenizer, and
-- matched by prefix; the 'simple' configuration neither stems nor drops
-- words. Queries must repeat this expression exactly to use the index.
CREATE INDEX threads_search ON threads USING gin (
  to_tsvector('simple'::regconfig, regexp_replace(title || ' ' || block_names, '[^[:alnum:]]+', ' ', 'g'))
);
