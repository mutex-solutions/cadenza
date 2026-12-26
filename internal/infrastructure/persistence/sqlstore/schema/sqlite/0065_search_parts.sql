-- Search inside the content: the words of each place in an artifact where
-- text is (a version's text or one of its pages, a question, what the owner
-- wrote, the agent's reply). Go makes the words (internal/pkg/searchtext) and
-- the store writes a row wherever it writes such text (sqlstore/searchindex.go).
-- Keep in step with schema/postgres/0065_search_parts.sql.
CREATE TABLE search_parts (
  key        INTEGER PRIMARY KEY,
  owner_id   TEXT NOT NULL,
  thread_id  TEXT NOT NULL,
  kind       TEXT NOT NULL,
  -- The post, question or reply the text is in.
  ref        TEXT NOT NULL,
  -- The page of a version with pages; empty elsewhere.
  page_id    TEXT NOT NULL,
  page_title TEXT NOT NULL,
  pos        BIGINT NOT NULL,
  words      TEXT NOT NULL
);
CREATE INDEX search_parts_thread ON search_parts (owner_id, thread_id);
CREATE INDEX search_parts_ref ON search_parts (ref);

-- The artifacts whose words are in search_parts. It starts empty: the server
-- reads the artifacts that are there already while it runs
-- (sqlstore/searchfill.go), and one that changes before its turn at once.
CREATE TABLE search_read (
  thread_id TEXT PRIMARY KEY
) WITHOUT ROWID;

-- One index answers a search: a row per artifact, numbered by
-- threads.search_key, with the words of its title, its block names and all its
-- places. So all words of a search are one lookup. It replaces the index over
-- titles alone (0033_search_words.sql): the ascii tokenizer splits at the
-- spaces and never disagrees with Go about a letter. search_docs is what each
-- row holds; whoever changes an artifact's places writes its row again
-- (sqlstore.refreshDoc).
CREATE VIEW search_docs AS
SELECT t.search_key AS doc, t.id AS thread_id, t.title_words || ' ' || t.block_words || ' ' || COALESCE((
  SELECT group_concat(p.words, ' ') FROM search_parts p WHERE p.owner_id = t.owner_id AND p.thread_id = t.id), '') AS words
FROM threads t WHERE t.search_key <> 0;

DROP TRIGGER threads_search_insert;
DROP TRIGGER threads_search_delete;
DROP TRIGGER threads_search_update;
DROP TABLE threads_search;
CREATE VIRTUAL TABLE threads_search USING fts5(
  words,
  content = '', contentless_delete = 1, detail = 'none',
  tokenize = 'ascii', prefix = '2 3'
);
INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs;

CREATE TRIGGER threads_search_insert AFTER INSERT ON threads BEGIN
  INSERT INTO search_keys (thread_id) VALUES (NEW.id);
  UPDATE threads SET search_key = last_insert_rowid() WHERE id = NEW.id;
  INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs WHERE thread_id = NEW.id;
END;
CREATE TRIGGER threads_search_update AFTER UPDATE OF title_words, block_words ON threads
WHEN OLD.search_key <> 0 AND (OLD.title_words <> NEW.title_words OR OLD.block_words <> NEW.block_words) BEGIN
  DELETE FROM threads_search WHERE rowid = OLD.search_key;
  INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs WHERE thread_id = NEW.id;
END;

-- Deleted content leaves the index with it, whoever deletes it. An artifact
-- takes its row along; a post, question or reply of an artifact that stays
-- has the row written again without its words.
CREATE TRIGGER threads_search_delete AFTER DELETE ON threads BEGIN
  DELETE FROM search_parts WHERE owner_id = OLD.owner_id AND thread_id = OLD.id;
  DELETE FROM search_read WHERE thread_id = OLD.id;
  DELETE FROM threads_search WHERE rowid = OLD.search_key;
  DELETE FROM search_keys WHERE key = OLD.search_key;
END;
CREATE TRIGGER search_parts_post_gone AFTER DELETE ON posts
WHEN EXISTS (SELECT 1 FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id) BEGIN
  DELETE FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id;
  DELETE FROM threads_search WHERE rowid = (SELECT search_key FROM threads WHERE id = OLD.thread_id);
  INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs WHERE thread_id = OLD.thread_id;
END;
CREATE TRIGGER search_parts_question_gone AFTER DELETE ON questions
WHEN EXISTS (SELECT 1 FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id) BEGIN
  DELETE FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id;
  DELETE FROM threads_search WHERE rowid = (SELECT search_key FROM threads WHERE id = OLD.thread_id);
  INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs WHERE thread_id = OLD.thread_id;
END;
CREATE TRIGGER search_parts_reply_gone AFTER DELETE ON replies
WHEN EXISTS (SELECT 1 FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id) BEGIN
  DELETE FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id;
  DELETE FROM threads_search WHERE rowid = (SELECT search_key FROM threads WHERE id = OLD.thread_id);
  INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs WHERE thread_id = OLD.thread_id;
END;
