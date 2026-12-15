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

-- Which agent made each thread, as search reads it: the agent and the repo
-- of its session. Kept on the row so one full-text query covers them; the
-- trigger below follows a thread handed to another session. Machine names
-- are not copied (a rename would rewrite every row of the machine): search
-- matches them through the machines table.
ALTER TABLE threads ADD COLUMN search_place TEXT NOT NULL DEFAULT '';

CREATE VIEW thread_places AS
SELECT t.id, trim(COALESCE(s.agent, '') || ' ' || COALESCE(s.repo, '')) AS place
FROM threads t
LEFT JOIN agent_sessions s ON s.id = t.session_id;

UPDATE threads SET search_place = (SELECT p.place FROM thread_places p WHERE p.id = threads.id);

CREATE TRIGGER threads_place_insert AFTER INSERT ON threads BEGIN
  UPDATE threads SET search_place = (SELECT p.place FROM thread_places p WHERE p.id = NEW.id) WHERE id = NEW.id;
END;

CREATE TRIGGER threads_place_update AFTER UPDATE OF session_id ON threads WHEN OLD.session_id <> NEW.session_id BEGIN
  UPDATE threads SET search_place = (SELECT p.place FROM thread_places p WHERE p.id = NEW.id) WHERE id = NEW.id;
END;

-- Full-text search over titles, block names and places (FTS5). Words are
-- split on anything that is not a letter or digit, like the Postgres index,
-- and matched by prefix. Each thread's index row is numbered by its
-- search_key, from search_keys: threads has no INTEGER PRIMARY KEY, so its
-- rowids may change on VACUUM (and VACUUM INTO, which backups use) and
-- can't number the index. Queries compare numbers, never read the index's
-- copy of the text.
CREATE TABLE search_keys (
  key       INTEGER PRIMARY KEY,
  thread_id TEXT NOT NULL UNIQUE
);
ALTER TABLE threads ADD COLUMN search_key INTEGER NOT NULL DEFAULT 0;

CREATE VIRTUAL TABLE threads_search USING fts5(
  title, block_names, search_place,
  tokenize = 'unicode61 remove_diacritics 0', prefix = '2 3'
);

INSERT INTO search_keys (thread_id) SELECT id FROM threads ORDER BY created_at, id;
UPDATE threads SET search_key = (SELECT k.key FROM search_keys k WHERE k.thread_id = threads.id);
INSERT INTO threads_search (rowid, title, block_names, search_place)
SELECT search_key, title, block_names, search_place FROM threads;

-- The counts read every artifact of the owner: this index holds all they
-- look at, so they never read the rows; it also walks one machine (Where)
-- newest first.
CREATE INDEX threads_owner_machine ON threads (owner_id, machine_id, updated_at, id, status, open_questions, session_id, search_key);

CREATE TRIGGER threads_search_insert AFTER INSERT ON threads BEGIN
  INSERT INTO search_keys (thread_id) VALUES (NEW.id);
  UPDATE threads SET search_key = (SELECT k.key FROM search_keys k WHERE k.thread_id = NEW.id) WHERE id = NEW.id;
  INSERT INTO threads_search (rowid, title, block_names, search_place)
  VALUES ((SELECT k.key FROM search_keys k WHERE k.thread_id = NEW.id), NEW.title, NEW.block_names,
    -- read, not NEW.search_place: the place trigger may not have run yet
    (SELECT p.place FROM thread_places p WHERE p.id = NEW.id));
END;

CREATE TRIGGER threads_search_delete AFTER DELETE ON threads BEGIN
  DELETE FROM threads_search WHERE rowid = (SELECT k.key FROM search_keys k WHERE k.thread_id = OLD.id);
  DELETE FROM search_keys WHERE thread_id = OLD.id;
END;

-- Only new searchable text touches the index; a post bumping updated_at or
-- the owner reading a thread does not.
CREATE TRIGGER threads_search_update AFTER UPDATE OF title, block_names, search_place ON threads
WHEN OLD.title <> NEW.title OR OLD.block_names <> NEW.block_names OR OLD.search_place <> NEW.search_place BEGIN
  UPDATE threads_search SET title = NEW.title, block_names = NEW.block_names, search_place = NEW.search_place
  WHERE rowid = (SELECT k.key FROM search_keys k WHERE k.thread_id = NEW.id);
END;
