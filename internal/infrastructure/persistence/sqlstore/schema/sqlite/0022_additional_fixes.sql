-- The agent's done summary on a thread (cadenza done --summary), and files
-- whose bytes still need deleting after a purge. Keep in step with
-- schema/postgres/0022_additional_fixes.sql.

ALTER TABLE threads ADD COLUMN summary TEXT NOT NULL DEFAULT '';

-- Pending garbage collection: a purge records the files it forgot here in
-- its transaction, and a sweep removes the row only after storage accepted
-- the delete, so a failed delete is retried.
CREATE TABLE pending_file_deletions (
  sha256 TEXT PRIMARY KEY
);
