-- Earlier invitations and links have no record of the sender's name.
ALTER TABLE share_invites ADD COLUMN sender_name TEXT NOT NULL DEFAULT '';
ALTER TABLE share_links ADD COLUMN sender_name TEXT NOT NULL DEFAULT '';
