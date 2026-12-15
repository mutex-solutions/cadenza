-- Sharing (ADR-0005, ADR-0012): share hosts and the copies sent to them,
-- copies held here (public, or for a person), consent, invites and agents'
-- publish requests. Keep in step with schema/postgres/0008_sharing.sql.

-- Share hosts this server publishes to, with the key made on each.
CREATE TABLE share_hosts (
  id                 TEXT PRIMARY KEY,
  owner_id           TEXT NOT NULL,
  name               TEXT NOT NULL,
  url                TEXT NOT NULL,
  host_key           TEXT NOT NULL,
  agents_may_publish BIGINT NOT NULL,
  publishes          BIGINT NOT NULL,
  created_at         BIGINT NOT NULL
);
CREATE INDEX share_hosts_owner ON share_hosts (owner_id, created_at);

-- Keys other servers publish to this one with. Only the hash is stored.
CREATE TABLE host_keys (
  id           TEXT PRIMARY KEY,
  owner_id     TEXT NOT NULL,
  label        TEXT NOT NULL,
  key_hash     TEXT NOT NULL UNIQUE,
  created_at   BIGINT NOT NULL,
  last_used_at BIGINT NOT NULL
);
CREATE INDEX host_keys_owner ON host_keys (owner_id, created_at);

-- What this server keeps of a copy it sent out: a reference (R27).
CREATE TABLE sent_copies (
  id           TEXT PRIMARY KEY,
  owner_id     TEXT NOT NULL,
  artifact_id  TEXT NOT NULL,
  title        TEXT NOT NULL,
  audience     TEXT NOT NULL,
  host_id      TEXT NOT NULL,
  remote_id    TEXT NOT NULL,
  copy_id      TEXT NOT NULL,
  link         TEXT NOT NULL,
  to_person    TEXT NOT NULL,
  recipient_id TEXT NOT NULL,
  version      BIGINT NOT NULL,
  sync         TEXT NOT NULL,
  sent_by      TEXT NOT NULL,
  created_at   BIGINT NOT NULL,
  updated_at   BIGINT NOT NULL,
  removed_at   BIGINT
);
CREATE INDEX sent_copies_artifact ON sent_copies (owner_id, artifact_id, created_at);
CREATE INDEX sent_copies_recipient ON sent_copies (owner_id, recipient_id);
CREATE INDEX sent_copies_sync ON sent_copies (sync, removed_at);

-- Copies held on this server: public ones (/p/) and copies for people (/s/).
CREATE TABLE copies (
  id         TEXT PRIMARY KEY,
  owner_id   TEXT NOT NULL,
  slug       TEXT NOT NULL UNIQUE,
  audience   TEXT NOT NULL,
  content    TEXT NOT NULL,
  origin     TEXT NOT NULL,
  sent_by    TEXT NOT NULL,
  key_id     TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  updated_at BIGINT NOT NULL,
  removed_at BIGINT
);
CREATE INDEX copies_owner ON copies (owner_id, audience, created_at);

-- Who a copy was sent to and where it stands for them (R60–R61, R71).
CREATE TABLE copy_recipients (
  copy_id    TEXT NOT NULL,
  person_id  TEXT NOT NULL,
  state      TEXT NOT NULL,
  prev_state TEXT NOT NULL,
  opened_at  BIGINT NOT NULL,
  created_at BIGINT NOT NULL,
  updated_at BIGINT NOT NULL,
  PRIMARY KEY (copy_id, person_id)
);
CREATE INDEX copy_recipients_person ON copy_recipients (person_id, created_at);

-- How an account appears to people here, and who may send to it (R63, R74).
CREATE TABLE share_profiles (
  owner_id     TEXT PRIMARY KEY,
  handle       TEXT NOT NULL,
  name         TEXT NOT NULL,
  email        TEXT NOT NULL,
  who_can_send TEXT NOT NULL
);
CREATE UNIQUE INDEX share_profiles_handle ON share_profiles (handle) WHERE handle <> '';
CREATE INDEX share_profiles_email ON share_profiles (email);

CREATE TABLE share_contacts (
  owner_id   TEXT NOT NULL,
  person_id  TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  PRIMARY KEY (owner_id, person_id)
);

CREATE TABLE share_blocks (
  owner_id   TEXT NOT NULL,
  person_id  TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  PRIMARY KEY (owner_id, person_id)
);

-- Block and report: the admins see the reported copy's snapshot (R66).
CREATE TABLE share_reports (
  id          TEXT PRIMARY KEY,
  reporter_id TEXT NOT NULL,
  person_id   TEXT NOT NULL,
  copy_id     TEXT NOT NULL,
  snapshot    TEXT NOT NULL,
  created_at  BIGINT NOT NULL
);

CREATE TABLE share_invites (
  id         TEXT PRIMARY KEY,
  sender_id  TEXT NOT NULL,
  email      TEXT NOT NULL,
  copy_id    TEXT NOT NULL,
  token_hash TEXT NOT NULL UNIQUE,
  created_at BIGINT NOT NULL,
  expires_at BIGINT NOT NULL,
  claimed_at BIGINT
);
CREATE INDEX share_invites_sender ON share_invites (sender_id, created_at);
CREATE INDEX share_invites_copy ON share_invites (copy_id);

-- Addresses that stopped all invites (R73).
CREATE TABLE invite_stops (
  email      TEXT PRIMARY KEY,
  created_at BIGINT NOT NULL
);

-- An agent asking to publish or send (R29, R41).
CREATE TABLE publish_requests (
  id          TEXT PRIMARY KEY,
  owner_id    TEXT NOT NULL,
  session_id  TEXT NOT NULL,
  machine_id  TEXT NOT NULL,
  agent       TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  dest        TEXT NOT NULL,
  host_id     TEXT NOT NULL,
  to_person   TEXT NOT NULL,
  sync        BIGINT NOT NULL,
  status      TEXT NOT NULL,
  created_at  BIGINT NOT NULL,
  decided_at  BIGINT NOT NULL
);
CREATE INDEX publish_requests_open ON publish_requests (owner_id, status, created_at);
