-- The library in pages (ADR-0010): stars, the index the pages walk, and
-- search over titles and block names. Keep in step with
-- schema/postgres/0005_library.sql.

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

-- What one attachment adds to block_names, as sqlstore.AttachmentNames
-- works it out. Data and file are JSON written by the server; a value that
-- is not valid JSON adds nothing instead of failing.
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

-- The view served the back-fill only; new posts add their names in Go
-- (sqlstore.AttachmentNames), where the data is already at hand.
DROP VIEW attachment_names;

-- Full-text search over titles and block names (FTS5). Words are split on
-- anything that is not a letter or digit, like the Postgres index, and
-- matched by prefix. Agents, repos and machines are matched in their own
-- tables, so handing a thread to another session or renaming a machine
-- rewrites nothing here.
--
-- The index is contentless and keeps only which rows hold each word
-- (detail=none): enough for prefix and AND queries, and the cheapest to
-- write. Each thread's index row is numbered by its search_key, from
-- search_keys: threads has no INTEGER PRIMARY KEY, so its rowids may change
-- on VACUUM (and VACUUM INTO, which backups use). A key of 0 means not
-- indexed yet.
--
-- The triggers stay small and free of subqueries: SQLite compiles a
-- statement's triggers every time it runs, and every post updates its
-- thread (setting the title), so a trigger on title is compiled per post.
CREATE TABLE search_keys (
  key       INTEGER PRIMARY KEY,
  thread_id TEXT NOT NULL UNIQUE
);
ALTER TABLE threads ADD COLUMN search_key INTEGER NOT NULL DEFAULT 0;

CREATE VIRTUAL TABLE threads_search USING fts5(
  title, block_names,
  content = '', columnsize = 0, detail = 'none',
  tokenize = 'unicode61 remove_diacritics 0', prefix = '2 3'
);

INSERT INTO search_keys (thread_id) SELECT id FROM threads ORDER BY created_at, id;
UPDATE threads SET search_key = (SELECT k.key FROM search_keys k WHERE k.thread_id = threads.id);
INSERT INTO threads_search (rowid, title, block_names) SELECT search_key, title, block_names FROM threads;

-- The counts read every artifact of the owner, grouped by machine and
-- author: this index holds all they look at, in that order, so they never
-- read the rows or sort. It leaves out updated_at, so the many writes that
-- change only that (every post) don't touch it.
CREATE INDEX threads_owner_counts ON threads (owner_id, machine_id, author, status, open_questions, session_id, search_key, id);
-- One machine's artifacts newest first (Where).
CREATE INDEX threads_owner_machine ON threads (owner_id, machine_id, updated_at, id);

CREATE TRIGGER threads_search_insert AFTER INSERT ON threads BEGIN
  INSERT INTO search_keys (thread_id) VALUES (NEW.id);
  UPDATE threads SET search_key = last_insert_rowid() WHERE id = NEW.id;
  INSERT INTO threads_search (rowid, title, block_names) VALUES (last_insert_rowid(), NEW.title, NEW.block_names);
END;

-- A contentless index forgets a row given exactly the text it was indexed
-- with, which the threads row still holds in OLD.
CREATE TRIGGER threads_search_delete AFTER DELETE ON threads WHEN OLD.search_key <> 0 BEGIN
  INSERT INTO threads_search (threads_search, rowid, title, block_names)
  VALUES ('delete', OLD.search_key, OLD.title, OLD.block_names);
  DELETE FROM search_keys WHERE key = OLD.search_key;
END;

-- A new title or new block names: the old words go, the new ones come.
CREATE TRIGGER threads_search_update AFTER UPDATE OF title, block_names ON threads
WHEN OLD.search_key <> 0 AND (OLD.title <> NEW.title OR OLD.block_names <> NEW.block_names) BEGIN
  INSERT INTO threads_search (threads_search, rowid, title, block_names)
  VALUES ('delete', OLD.search_key, OLD.title, OLD.block_names);
  INSERT INTO threads_search (rowid, title, block_names) VALUES (NEW.search_key, NEW.title, NEW.block_names);
END;
