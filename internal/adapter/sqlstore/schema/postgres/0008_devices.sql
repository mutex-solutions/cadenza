-- Local mode device approval (R67, ADR-0011). Keep in step with the other
-- engine's 0008_devices.sql.

-- A phone or browser approved once. Its web sessions carry its id, so
-- removing it signs it out.
CREATE TABLE trusted_devices (
  id           TEXT PRIMARY KEY,
  owner_id     TEXT NOT NULL,
  name         TEXT NOT NULL,
  created_at   BIGINT NOT NULL,
  last_seen_at BIGINT NOT NULL,
  removed_at   BIGINT
);
CREATE INDEX trusted_devices_owner ON trusted_devices (owner_id, created_at);

-- A new device asking to be approved: it shows the code, a trusted device
-- or the server console approves it, and the device collects its session
-- with the secret.
CREATE TABLE device_requests (
  id          TEXT PRIMARY KEY,
  code        TEXT NOT NULL,
  secret_hash TEXT NOT NULL,
  name        TEXT NOT NULL,
  status      TEXT NOT NULL,
  owner_id    TEXT NOT NULL DEFAULT '',
  device_id   TEXT NOT NULL DEFAULT '',
  created_at  BIGINT NOT NULL,
  expires_at  BIGINT NOT NULL
);
CREATE INDEX device_requests_code ON device_requests (code, status);

ALTER TABLE web_sessions ADD COLUMN device_id TEXT NOT NULL DEFAULT '';
CREATE INDEX web_sessions_device ON web_sessions (device_id);
