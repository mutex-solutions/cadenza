-- Upload grants carry the id of the grant that signed the PUT, so a stored
-- blob can be claimed only after its bytes were uploaded through that grant
-- (security fix after v0.2). Keep in step with
-- schema/postgres/0017_upload_proof.sql.
ALTER TABLE upload_grants ADD COLUMN upload_id TEXT NOT NULL DEFAULT '';
