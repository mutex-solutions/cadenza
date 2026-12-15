-- Signing in (build step 4a, ADR-0015). Keep in step with
-- schema/postgres/0007_signin.sql.

-- Until accounts land (build step 4), the owners table holds what sign-in
-- needs of an account: the email links go to, a name and a role. An account
-- made by SSO has no password ('').
ALTER TABLE owners ADD COLUMN email TEXT NOT NULL DEFAULT '';
ALTER TABLE owners ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE owners ADD COLUMN role TEXT NOT NULL DEFAULT 'owner';
CREATE UNIQUE INDEX owners_email ON owners (email) WHERE email <> '';

-- A signed-in device is a browser or phone where someone is signed in (words.md). Its
-- token is a browser's session cookie or an app's short access token; only
-- the hash is stored. idle_ms > 0 ends it after that long unused (SSO).
CREATE TABLE signin_devices (
  id               TEXT PRIMARY KEY,
  owner_id         TEXT NOT NULL,
  kind             TEXT NOT NULL,
  name             TEXT NOT NULL,
  location         TEXT NOT NULL,
  method           TEXT NOT NULL,
  token_hash       TEXT NOT NULL UNIQUE,
  token_expires_at BIGINT NOT NULL,
  created_at       BIGINT NOT NULL,
  last_used_at     BIGINT NOT NULL,
  expires_at       BIGINT NOT NULL,
  idle_ms          BIGINT NOT NULL,
  ended_at         BIGINT
);
CREATE INDEX signin_devices_owner ON signin_devices (owner_id, ended_at);

-- Browsers signed in before v0.2 stay signed in, as devices.
INSERT INTO signin_devices (id, owner_id, kind, name, location, method, token_hash, token_expires_at, created_at, last_used_at, expires_at, idle_ms)
SELECT 'd' || substr(token_hash, 1, 24), owner_id, 'browser', 'Browser', '', 'password', token_hash, expires_at, created_at, created_at, expires_at, 0
FROM web_sessions;
DROP TABLE web_sessions;

-- An app's refresh tokens: each works once; using one again ends the device.
CREATE TABLE refresh_tokens (
  token_hash TEXT PRIMARY KEY,
  device_id  TEXT NOT NULL,
  owner_id   TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  expires_at BIGINT NOT NULL,
  used_at    BIGINT
);
CREATE INDEX refresh_tokens_device ON refresh_tokens (device_id);

CREATE TABLE passkeys (
  id              TEXT PRIMARY KEY,
  owner_id        TEXT NOT NULL,
  name            TEXT NOT NULL,
  public_key      TEXT NOT NULL,
  sign_count      BIGINT NOT NULL,
  aaguid          TEXT NOT NULL,
  transports      TEXT NOT NULL,
  backup_eligible BOOLEAN NOT NULL,
  backup_state    BOOLEAN NOT NULL,
  created_at      BIGINT NOT NULL,
  last_used_at    BIGINT NOT NULL
);
CREATE INDEX passkeys_owner ON passkeys (owner_id);

CREATE TABLE recovery_codes (
  code_hash  TEXT PRIMARY KEY,
  owner_id   TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  used_at    BIGINT
);
CREATE INDEX recovery_codes_owner ON recovery_codes (owner_id);

-- The short-lived steps of a sign-in (a passkey ceremony, an email link, an
-- SSO round trip, an app's one-time code), named by the hash of a secret and
-- taken at most once.
CREATE TABLE signin_steps (
  id_hash      TEXT PRIMARY KEY,
  kind         TEXT NOT NULL,
  owner_id     TEXT NOT NULL,
  binding_hash TEXT NOT NULL,
  data         TEXT NOT NULL,
  created_at   BIGINT NOT NULL,
  expires_at   BIGINT NOT NULL
);
CREATE INDEX signin_steps_expires ON signin_steps (expires_at);

CREATE TABLE sso_identities (
  issuer     TEXT NOT NULL,
  subject    TEXT NOT NULL,
  owner_id   TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  PRIMARY KEY (issuer, subject)
);

CREATE TABLE security_log (
  id       TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL,
  at       BIGINT NOT NULL,
  kind     TEXT NOT NULL,
  method   TEXT NOT NULL,
  device   TEXT NOT NULL,
  location TEXT NOT NULL,
  detail   TEXT NOT NULL
);
CREATE INDEX security_log_owner_at ON security_log (owner_id, at);

-- The server's sign-in settings, one row of JSON.
CREATE TABLE signin_settings (
  id         INTEGER PRIMARY KEY CHECK (id = 1),
  data       TEXT NOT NULL,
  updated_at BIGINT NOT NULL
);
