-- Search finds a word inside text written without spaces (Chinese, Japanese,
-- Thai): the words are made again by the newer rules (internal/pkg/searchtext).
-- Keep in step with schema/postgres/0066_search_letters.sql.

-- made_words holds the words of titles and block names: Go fills it just
-- before this file runs, in the same transaction (sqlstore/makewords.go).
-- Most artifacts keep theirs, so only the others are written.
UPDATE threads SET
  title_words = (SELECT w.title_words FROM made_words w WHERE w.thread_id = threads.id),
  block_words = (SELECT w.block_words FROM made_words w WHERE w.thread_id = threads.id)
WHERE EXISTS (SELECT 1 FROM made_words w WHERE w.thread_id = threads.id
  AND (w.title_words <> threads.title_words OR w.block_words <> threads.block_words));
DROP TABLE IF EXISTS made_words;

-- The server reads the content again while it runs (sqlstore/searchfill.go).
DELETE FROM search_read;
DELETE FROM search_parts;
INSERT INTO threads_search (threads_search) VALUES ('delete-all');
INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs;
