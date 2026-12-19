-- An owner made by email setup (CADENZA_OWNER_EMAIL) never takes the v0.1
-- path where the password alone signs in while there is no passkey: a
-- password set for it later follows the sign-in settings. 1 for such an
-- owner, 0 for one made with a password.
ALTER TABLE owners ADD COLUMN email_setup BIGINT NOT NULL DEFAULT 0;
-- An owner with no password could only come from email setup (a build of it
-- that ran before this column existed): mark it.
UPDATE owners SET email_setup = 1 WHERE password_hash = '';
