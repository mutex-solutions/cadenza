-- One grant per upload, not per file, so that two uploads of the same file at
-- the same moment don't end each other. session_id is the agent session it was
-- handed to, '' for the owner. Keep in step with
-- schema/sqlite/0058_upload_slots.sql.
ALTER TABLE upload_grants DROP CONSTRAINT upload_grants_pkey;
ALTER TABLE upload_grants ADD COLUMN session_id TEXT NOT NULL DEFAULT '';
ALTER TABLE upload_grants ADD PRIMARY KEY (owner_id, sha256, upload_id);
