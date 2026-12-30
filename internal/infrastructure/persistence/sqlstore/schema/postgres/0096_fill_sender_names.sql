-- Links and invitations from before 0093 get the name their sender has now.
-- Without a name on the profile, or without a profile, it stays empty.
UPDATE share_links SET sender_name = COALESCE((SELECT p.name FROM share_profiles p WHERE p.owner_id = share_links.owner_id), '')
  WHERE sender_name = '';
UPDATE share_invites SET sender_name = COALESCE((SELECT p.name FROM share_profiles p WHERE p.owner_id = share_invites.sender_id), '')
  WHERE sender_name = '';
