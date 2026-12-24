-- A canvas draft remembers the published version its text was made from, so
-- that it is not published over a newer one unseen, whichever device opens it.
-- 0: not known, as for drafts saved before. Keep in step with
-- schema/postgres/0037_draft_base_version.sql.
ALTER TABLE drafts ADD COLUMN base_version BIGINT NOT NULL DEFAULT 0;
