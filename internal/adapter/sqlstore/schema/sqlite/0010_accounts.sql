-- Modes and accounts (ADR-0011, R34-R36, R65-R68, R75). Keep in step with
-- schema/postgres/0010_accounts.sql.

-- Each account is its own workspace: its id is the owner_id on everything it
-- owns. The owners table keeps the v0.1 password, a sign-in credential; this
-- table is who the account is and what it may run.
CREATE TABLE accounts (
  id           TEXT PRIMARY KEY,
  email        TEXT NOT NULL,
  name         TEXT NOT NULL,
  role         TEXT NOT NULL,
  created_at   BIGINT NOT NULL,
  suspended_at BIGINT
);
CREATE UNIQUE INDEX accounts_email ON accounts (email) WHERE email <> '';
-- There is one owner (R65).
CREATE UNIQUE INDEX accounts_one_owner ON accounts (role) WHERE role = 'owner';

-- The v0.1 owner is the first account.
INSERT INTO accounts (id, email, name, role, created_at)
SELECT id, '', '', 'owner', created_at FROM owners ORDER BY created_at LIMIT 1;

-- A server upgraded from v0.1 had a password, so it stays signed-in: Public.
-- A fresh server starts Local (build overview §3).
INSERT INTO settings (key, value) SELECT 'server_mode', 'public' WHERE EXISTS (SELECT 1 FROM owners);

CREATE TABLE invites (
  id          TEXT PRIMARY KEY,
  token_hash  TEXT NOT NULL UNIQUE,
  email       TEXT NOT NULL,
  role        TEXT NOT NULL,
  invited_by  TEXT NOT NULL,
  created_at  BIGINT NOT NULL,
  expires_at  BIGINT NOT NULL,
  accepted_by TEXT NOT NULL,
  closed_at   BIGINT
);
-- Invites per inviter per day (T17).
CREATE INDEX invites_by ON invites (invited_by, created_at);

-- Addresses that asked for no more invites (the link in every invite email).
CREATE TABLE invite_stops (
  email      TEXT PRIMARY KEY,
  created_at BIGINT NOT NULL
);

-- Limits set for one account; the server's defaults apply to the rest.
CREATE TABLE quotas (
  owner_id      TEXT PRIMARY KEY,
  max_artifacts BIGINT NOT NULL,
  max_bytes     BIGINT NOT NULL,
  updated_at    BIGINT NOT NULL
);

-- Reports of copies and people. The snapshot is the reported copy as it was,
-- the one piece of anyone's content admins see (R66).
CREATE TABLE account_reports (
  id          TEXT PRIMARY KEY,
  kind        TEXT NOT NULL,
  account_id  TEXT NOT NULL,
  target_ref  TEXT NOT NULL,
  title       TEXT NOT NULL,
  reason      TEXT NOT NULL,
  reporter    TEXT NOT NULL,
  snapshot    TEXT NOT NULL,
  status      TEXT NOT NULL,
  handled_by  TEXT NOT NULL,
  note        TEXT NOT NULL,
  created_at  BIGINT NOT NULL,
  closed_at   BIGINT
);
CREATE INDEX account_reports_status ON account_reports (status, created_at);

-- What admins did (T13).
CREATE TABLE admin_log (
  id      TEXT PRIMARY KEY,
  at      BIGINT NOT NULL,
  actor   TEXT NOT NULL,
  action  TEXT NOT NULL,
  target  TEXT NOT NULL,
  detail  TEXT NOT NULL
);
CREATE INDEX admin_log_at ON admin_log (at);
