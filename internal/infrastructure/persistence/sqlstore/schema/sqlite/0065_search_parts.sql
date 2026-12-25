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

-- The index is like the one over titles (0033_search_words.sql): the ascii
-- tokenizer splits at the spaces and never disagrees with Go about a letter.
-- It holds one row per artifact, numbered by threads.search_key like the
-- title index, with the words of all its places: a search reads the
-- artifacts from the index alone. The store writes the row again after it
-- changes an artifact's places (sqlstore.refreshDoc).
CREATE VIRTUAL TABLE search_parts_fts USING fts5(
  words,
  content = '', contentless_delete = 1, detail = 'none',
  tokenize = 'ascii', prefix = '2 3'
);

-- Deleted content leaves the index with it, whoever deletes it. An artifact
-- takes its row along; a post, question or reply of an artifact that stays
-- has the row written again without its words.
CREATE TRIGGER search_parts_thread_gone AFTER DELETE ON threads BEGIN
  DELETE FROM search_parts WHERE owner_id = OLD.owner_id AND thread_id = OLD.id;
  DELETE FROM search_parts_fts WHERE rowid = OLD.search_key;
  DELETE FROM search_read WHERE thread_id = OLD.id;
END;
CREATE TRIGGER search_parts_post_gone AFTER DELETE ON posts
WHEN EXISTS (SELECT 1 FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id) BEGIN
  DELETE FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id;
  DELETE FROM search_parts_fts WHERE rowid = (SELECT search_key FROM threads WHERE id = OLD.thread_id);
  INSERT INTO search_parts_fts (rowid, words)
  SELECT t.search_key, group_concat(p.words, ' ') FROM threads t
  JOIN search_parts p ON p.owner_id = t.owner_id AND p.thread_id = t.id
  WHERE t.id = OLD.thread_id AND t.search_key <> 0 GROUP BY t.search_key;
END;
CREATE TRIGGER search_parts_question_gone AFTER DELETE ON questions
WHEN EXISTS (SELECT 1 FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id) BEGIN
  DELETE FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id;
  DELETE FROM search_parts_fts WHERE rowid = (SELECT search_key FROM threads WHERE id = OLD.thread_id);
  INSERT INTO search_parts_fts (rowid, words)
  SELECT t.search_key, group_concat(p.words, ' ') FROM threads t
  JOIN search_parts p ON p.owner_id = t.owner_id AND p.thread_id = t.id
  WHERE t.id = OLD.thread_id AND t.search_key <> 0 GROUP BY t.search_key;
END;
CREATE TRIGGER search_parts_reply_gone AFTER DELETE ON replies
WHEN EXISTS (SELECT 1 FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id) BEGIN
  DELETE FROM search_parts WHERE ref = OLD.id AND owner_id = OLD.owner_id;
  DELETE FROM search_parts_fts WHERE rowid = (SELECT search_key FROM threads WHERE id = OLD.thread_id);
  INSERT INTO search_parts_fts (rowid, words)
  SELECT t.search_key, group_concat(p.words, ' ') FROM threads t
  JOIN search_parts p ON p.owner_id = t.owner_id AND p.thread_id = t.id
  WHERE t.id = OLD.thread_id AND t.search_key <> 0 GROUP BY t.search_key;
END;
