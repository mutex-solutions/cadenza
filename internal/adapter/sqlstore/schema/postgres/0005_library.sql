-- The library in pages (ADR-0010): stars, the index the pages walk, and
-- search over titles and block names. Keep in step with
-- schema/sqlite/0005_library.sql.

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

-- The counts read every artifact of the owner, grouped by machine and
-- author: this index holds all they look at, in that order, so they never
-- read the rows or sort. It leaves out updated_at, so the many writes that
-- change only that (every post) don't touch it.
CREATE INDEX threads_owner_counts ON threads (owner_id, machine_id, author, status, open_questions, session_id, id);
-- One machine's artifacts newest first (Where).
CREATE INDEX threads_owner_machine ON threads (owner_id, machine_id, updated_at, id);

-- The names of the blocks each thread's posts used: template names, slot
-- names and file names, each set once. Search reads them with the title.
ALTER TABLE threads ADD COLUMN block_names TEXT NOT NULL DEFAULT '';

-- What one attachment adds to block_names, as sqlstore.AttachmentNames
-- works it out. Data and file are JSON written by the server; a value that
-- is not valid JSON adds nothing instead of failing.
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

-- The function served the back-fill only; new posts add their names in Go
-- (sqlstore.AttachmentNames), where the data is already at hand.
DROP FUNCTION attachment_names(TEXT, TEXT, TEXT);

-- Full-text search over titles and block names. Words are split on
-- anything that is not a letter or digit, like SQLite's unicode61
-- tokenizer, and matched by prefix; the 'simple' configuration neither stems
-- nor drops words. Agents, repos and machines are matched in their own
-- tables. Queries must repeat this expression exactly to use the index
-- (sqlstore.SearchVector).
CREATE INDEX threads_search ON threads USING gin (
  to_tsvector('simple'::regconfig, regexp_replace(title || ' ' || block_names, '[^[:alnum:]]+', ' ', 'g'))
);
