-- Every file a version or a reply uses is on record in artifact_files. Imports
-- of an export taken while artifacts changed, and replies with a photo's
-- preview, could leave some out. Keep in step with
-- schema/postgres/0036_file_index.sql.

-- found_files holds the files the stored content uses: Go fills it just before
-- this file runs, in the same transaction (sqlstore/fileindex.go). It is
-- named here again so that sqlc knows it.
CREATE TABLE IF NOT EXISTS found_files (owner_id TEXT NOT NULL, sha256 TEXT NOT NULL, thread_id TEXT NOT NULL);
INSERT INTO artifact_files (owner_id, sha256, thread_id)
SELECT DISTINCT u.owner_id, u.sha256, u.thread_id
FROM found_files u JOIN files f ON f.owner_id = u.owner_id AND f.sha256 = u.sha256
WHERE u.thread_id <> ''
ON CONFLICT (owner_id, sha256, thread_id) DO NOTHING;
DROP TABLE found_files;
