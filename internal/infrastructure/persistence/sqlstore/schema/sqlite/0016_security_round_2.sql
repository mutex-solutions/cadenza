-- Security fixes after the v0.2 review. Keep in step with
-- schema/postgres/0016_security_round_2.sql.

-- An app device signed in from another sign-in (its parent): a browser's
-- device id, or "ws:" and the hash of a Local-mode web session. The app is
-- signed out with it.
ALTER TABLE signin_devices ADD COLUMN parent_id TEXT NOT NULL DEFAULT '';

-- The sign-in a push device was registered from: it stops getting
-- notifications once that sign-in ends (Device.Parent's form; '' for none).
ALTER TABLE devices ADD COLUMN signin_ref TEXT NOT NULL DEFAULT '';
