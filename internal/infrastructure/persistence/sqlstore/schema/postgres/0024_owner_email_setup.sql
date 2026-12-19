-- An owner made by email setup (CADENZA_OWNER_EMAIL) never takes the v0.1
-- path where the password alone signs in while there is no passkey: a
-- password set for it later follows the sign-in settings. 1 for such an
-- owner, 0 for one made with a password.
ALTER TABLE owners ADD COLUMN email_setup BIGINT NOT NULL DEFAULT 0;
