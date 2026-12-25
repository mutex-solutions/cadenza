-- Every upload first drops its owner's grants older than a day. Without the
-- time in an index that read all of the owner's grants, and since 0058 each
-- upload adds one. Keep in step with schema/postgres/0063_upload_grants_age.sql.
CREATE INDEX upload_grants_age ON upload_grants (owner_id, created_at);
