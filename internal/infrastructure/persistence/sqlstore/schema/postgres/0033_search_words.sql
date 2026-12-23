-- Search over words made in Go (internal/pkg/searchtext) instead of by each
-- engine: the same on every database whatever its locale, accents composed,
-- and an accented word also without its accents. Keep in step with
-- schema/sqlite/0033_search_words.sql.

-- The words of title and of block_names, separated by spaces. The store
-- writes them whenever it writes those.
ALTER TABLE threads ADD COLUMN title_words TEXT NOT NULL DEFAULT '';
ALTER TABLE threads ADD COLUMN block_words TEXT NOT NULL DEFAULT '';

DROP INDEX threads_search;

-- made_words holds the words of the artifacts there already: Go fills it
-- just before this file runs, in the same transaction (sqlstore/makewords.go).
UPDATE threads SET
  title_words = (SELECT w.title_words FROM made_words w WHERE w.thread_id = threads.id),
  block_words = (SELECT w.block_words FROM made_words w WHERE w.thread_id = threads.id);
DROP TABLE IF EXISTS made_words;

-- The words go in as they are: no text search parser or dictionary, which
-- would ask the database's locale what a letter is. Queries must repeat this
-- expression exactly to use the index (sqlstore.SearchVector).
CREATE INDEX threads_search ON threads USING gin (
  array_to_tsvector(string_to_array(title_words, ' ') || string_to_array(block_words, ' '))
);
