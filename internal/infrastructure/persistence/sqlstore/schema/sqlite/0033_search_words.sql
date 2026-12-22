-- Search over words made in Go (internal/pkg/searchtext) instead of by each
-- engine: the same on every database whatever its locale, accents composed,
-- and an accented word also without its accents. Keep in step with
-- schema/postgres/0033_search_words.sql.

-- The words of title and of block_names, separated by spaces. The store
-- writes them whenever it writes those.
ALTER TABLE threads ADD COLUMN title_words TEXT NOT NULL DEFAULT '';
ALTER TABLE threads ADD COLUMN block_words TEXT NOT NULL DEFAULT '';

DROP TRIGGER threads_search_insert;
DROP TRIGGER threads_search_delete;
DROP TRIGGER threads_search_update;
DROP TABLE threads_search;

-- made_words holds the words of the artifacts there already: Go fills it
-- just before this file runs, in the same transaction (sqlstore/makewords.go).
UPDATE threads SET
  title_words = (SELECT w.title_words FROM made_words w WHERE w.thread_id = threads.id),
  block_words = (SELECT w.block_words FROM made_words w WHERE w.thread_id = threads.id);
DROP TABLE IF EXISTS made_words;

-- The index is as it was (schema/sqlite/0005_library.sql), over the words.
-- The ascii tokenizer splits at the spaces and takes everything outside
-- ASCII as part of a word, so it never disagrees with Go about a letter.
CREATE VIRTUAL TABLE threads_search USING fts5(
  title_words, block_words,
  content = '', columnsize = 0, detail = 'none',
  tokenize = 'ascii', prefix = '2 3'
);
INSERT INTO threads_search (rowid, title_words, block_words)
SELECT search_key, title_words, block_words FROM threads WHERE search_key <> 0;

CREATE TRIGGER threads_search_insert AFTER INSERT ON threads BEGIN
  INSERT INTO search_keys (thread_id) VALUES (NEW.id);
  UPDATE threads SET search_key = last_insert_rowid() WHERE id = NEW.id;
  INSERT INTO threads_search (rowid, title_words, block_words) VALUES (last_insert_rowid(), NEW.title_words, NEW.block_words);
END;

CREATE TRIGGER threads_search_delete AFTER DELETE ON threads WHEN OLD.search_key <> 0 BEGIN
  INSERT INTO threads_search (threads_search, rowid, title_words, block_words)
  VALUES ('delete', OLD.search_key, OLD.title_words, OLD.block_words);
  DELETE FROM search_keys WHERE key = OLD.search_key;
END;

CREATE TRIGGER threads_search_update AFTER UPDATE OF title_words, block_words ON threads
WHEN OLD.search_key <> 0 AND (OLD.title_words <> NEW.title_words OR OLD.block_words <> NEW.block_words) BEGIN
  INSERT INTO threads_search (threads_search, rowid, title_words, block_words)
  VALUES ('delete', OLD.search_key, OLD.title_words, OLD.block_words);
  INSERT INTO threads_search (rowid, title_words, block_words) VALUES (NEW.search_key, NEW.title_words, NEW.block_words);
END;
