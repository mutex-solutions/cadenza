-- A draft's id belongs to its account: two accounts can have the same one.
-- Keep in step with schema/sqlite/0064_draft_owner_key.sql.
ALTER TABLE drafts DROP CONSTRAINT drafts_pkey;
ALTER TABLE drafts ADD PRIMARY KEY (owner_id, id);
