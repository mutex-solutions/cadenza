-- Everybody gets a handle. An account without a live one has one kept for it
-- (kept), and a handle its owner gave up, lost or left with their account
-- stays out of others' reach for a while (share_old_handles).
-- Keep in step with schema/postgres/0068_handles.sql.
ALTER TABLE share_profiles ADD COLUMN kept TEXT NOT NULL DEFAULT '';
ALTER TABLE share_profiles ADD COLUMN kept_from TEXT NOT NULL DEFAULT '';
-- The live or kept handle in the form that look-alikes share
-- (sharingdomain.Skeleton). Not unique: older look-alikes both stay.
ALTER TABLE share_profiles ADD COLUMN handle_key TEXT NOT NULL DEFAULT '';
ALTER TABLE share_profiles ADD COLUMN asked BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE share_profiles ADD COLUMN changed_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE share_profiles ADD COLUMN taken TEXT NOT NULL DEFAULT '';
CREATE INDEX share_profiles_key ON share_profiles (handle_key) WHERE handle_key <> '';

-- rn and vv become letters no handle has, so the steps after them, which work
-- on what is left, can't change them.
UPDATE share_profiles SET handle_key = LOWER(
  REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(handle,
    'rn', 'M'), 'vv', 'W'), '0', 'o'), '1', 'l'), 'i', 'l'), '5', 's'), '3', 'e'), '.', ''), '-', ''), '_', ''));

-- Nobody who has an account already is asked for a handle.
UPDATE share_profiles SET asked = TRUE;
INSERT INTO share_profiles (owner_id, handle, name, email, who_can_send, asked)
SELECT id, '', '', '', 'approve', TRUE FROM accounts WHERE id NOT IN (SELECT owner_id FROM share_profiles);

-- key_hash is a keyed hash of the look-alike form. Of a deleted account only
-- the hash and the times stay.
CREATE TABLE share_old_handles (
  id         TEXT PRIMARY KEY,
  key_hash   TEXT NOT NULL,
  owner_id   TEXT NOT NULL,
  handle     TEXT NOT NULL,
  why        TEXT NOT NULL,
  ended_at   BIGINT NOT NULL,
  held_until BIGINT NOT NULL
);
CREATE INDEX share_old_handles_hash ON share_old_handles (key_hash);
CREATE INDEX share_old_handles_owner ON share_old_handles (owner_id);
