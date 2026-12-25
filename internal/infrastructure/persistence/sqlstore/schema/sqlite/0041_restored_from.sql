-- A version that puts an earlier one back names it by its number.
-- 0: made in the usual way. Keep in step with
-- schema/postgres/0041_restored_from.sql.
ALTER TABLE posts ADD COLUMN restored_from BIGINT NOT NULL DEFAULT 0;
