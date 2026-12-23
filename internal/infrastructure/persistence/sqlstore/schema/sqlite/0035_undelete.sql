-- What undoing a delete needs of a deleted artifact: its row, rule, grants,
-- the owner's star and its draft, as JSON the store writes and reads
-- (sqlite/undelete.go). Empty for one deleted before this column: it can't be
-- brought back. Keep in step with schema/postgres/0035_undelete.sql.
ALTER TABLE deleted_artifacts ADD COLUMN snapshot TEXT NOT NULL DEFAULT '';
