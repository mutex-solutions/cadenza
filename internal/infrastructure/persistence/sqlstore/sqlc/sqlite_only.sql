-- For sqlc alone, after SQLite's migrations: never run on a database.
-- What only SQLite has is hidden from the shared queries, so that sqlc writes
-- the same Go for both engines (pgstatements checks it).
ALTER TABLE threads DROP COLUMN search_key;
DROP TABLE search_keys;
DROP TABLE search_docs;
DROP TABLE threads_search;
DROP TABLE copy_heads_made;
