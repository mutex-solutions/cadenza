-- A new canvas whose draft says only_owner starts hidden and for the owner
-- only when it gets its first version. Keep in step with
-- schema/postgres/0060_draft_only_owner.sql.
ALTER TABLE drafts ADD COLUMN only_owner BOOLEAN NOT NULL DEFAULT FALSE;
