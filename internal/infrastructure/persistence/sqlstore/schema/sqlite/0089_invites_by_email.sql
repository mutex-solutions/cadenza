-- The open invitations to an address are found by the address: stopping them,
-- and counting those that wait for it, read every invitation there was.
-- Keep in step with schema/postgres/0089_invites_by_email.sql.
CREATE INDEX invites_open_email ON invites (email) WHERE closed_at IS NULL;
CREATE INDEX share_invites_open_email ON share_invites (email) WHERE claimed_at IS NULL;
