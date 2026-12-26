-- Search finds a word inside text written without spaces (Chinese, Japanese,
-- Thai): the words are made again by the newer rules (internal/pkg/searchtext).
-- Keep in step with schema/sqlite/0066_search_letters.sql.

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

-- The same document as before, in a function that says what it costs: the
-- planner takes the plain expression for free and would rather make the
-- document of every row again than use the index. Not LANGUAGE sql, which is
-- replaced by its body, cost and all.
CREATE FUNCTION search_parts_vector(words TEXT) RETURNS tsvector
LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE COST 10000 AS $$
BEGIN
  RETURN array_to_tsvector(string_to_array(words, ' '));
END $$;
DROP INDEX search_parts_words;
CREATE INDEX search_parts_words ON search_parts USING gin (search_parts_vector(words));
-- Without statistics it uses the index for a word that is everywhere, too.
ALTER INDEX search_parts_words ALTER COLUMN 1 SET STATISTICS 0;
