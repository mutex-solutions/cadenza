-- The open invitations to an address are found by the address: stopping them,
-- and counting those that wait for it, read every invitation there was. Hash
-- indexes, because an address may be longer than a B-tree entry can be.
-- Keep in step with schema/sqlite/0089_invites_by_email.sql.
CREATE INDEX invites_open_email ON invites USING hash (email) WHERE closed_at IS NULL;
CREATE INDEX share_invites_open_email ON share_invites USING hash (email) WHERE claimed_at IS NULL;
