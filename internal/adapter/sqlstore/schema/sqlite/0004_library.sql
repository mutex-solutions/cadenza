-- The library in pages (ADR-0010): stars, the index the pages walk, and
-- search over titles and block names. Keep in step with
-- schema/postgres/0004_library.sql.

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
CREATE VIEW attachment_names AS
SELECT a.post_id, a.idx, trim(
  a.template || ' ' ||
  COALESCE((SELECT group_concat(j.key, ' ') FROM json_each(CASE WHEN json_valid(a.data) THEN a.data ELSE '{}' END) j
            WHERE typeof(j.key) = 'text'), '') || ' ' ||
  COALESCE(json_extract(CASE WHEN json_valid(a.file) THEN a.file ELSE '{}' END, '$.name'), '')
) AS names
FROM attachments a;

-- Back-fill, each set of names once, in the order the posts first used them.
UPDATE threads SET block_names = COALESCE((
  SELECT substr(group_concat(n.names, ' '), 1, 2000)
  FROM (SELECT an.names, MIN(p.seq * 1000 + an.idx) AS first_use
        FROM attachment_names an JOIN posts p ON p.id = an.post_id
        WHERE p.thread_id = threads.id AND an.names <> '' GROUP BY an.names ORDER BY first_use) n
), '');

-- Each attachment adds its names unless the thread has them already; the
-- list stops growing at 2,000 characters.
CREATE TRIGGER attachments_block_names AFTER INSERT ON attachments BEGIN
  UPDATE threads
  SET block_names = substr(trim(block_names || ' ' ||
    (SELECT an.names FROM attachment_names an WHERE an.post_id = NEW.post_id AND an.idx = NEW.idx)), 1, 2000)
  WHERE id = (SELECT p.thread_id FROM posts p WHERE p.id = NEW.post_id)
    AND instr(' ' || block_names || ' ',
      ' ' || (SELECT an.names FROM attachment_names an WHERE an.post_id = NEW.post_id AND an.idx = NEW.idx) || ' ') = 0;
END;

-- Full-text search over titles and block names (FTS5, external content: the
-- index holds tokens only and reads the text from threads by rowid). Words
-- are split on anything that is not a letter or digit, like the Postgres
-- index, and matched by prefix. A migration that rebuilds threads (which
-- renumbers rowids) must end with INSERT INTO threads_search(threads_search)
-- VALUES ('rebuild').
CREATE VIRTUAL TABLE threads_search USING fts5(
  title, block_names,
  content = 'threads', content_rowid = 'rowid',
  tokenize = 'unicode61 remove_diacritics 0', prefix = '2 3'
);
INSERT INTO threads_search(threads_search) VALUES ('rebuild');

CREATE TRIGGER threads_search_insert AFTER INSERT ON threads BEGIN
  INSERT INTO threads_search (rowid, title, block_names) VALUES (NEW.rowid, NEW.title, NEW.block_names);
END;

CREATE TRIGGER threads_search_delete AFTER DELETE ON threads BEGIN
  INSERT INTO threads_search (threads_search, rowid, title, block_names) VALUES ('delete', OLD.rowid, OLD.title, OLD.block_names);
END;

-- Only a new title or new block names touch the index; a post bumping
-- updated_at or the owner reading a thread does not.
CREATE TRIGGER threads_search_update AFTER UPDATE OF title, block_names ON threads
WHEN OLD.title <> NEW.title OR OLD.block_names <> NEW.block_names BEGIN
  INSERT INTO threads_search (threads_search, rowid, title, block_names) VALUES ('delete', OLD.rowid, OLD.title, OLD.block_names);
  INSERT INTO threads_search (rowid, title, block_names) VALUES (NEW.rowid, NEW.title, NEW.block_names);
END;
