-- Letting an agent's program use a key without giving the agent the key.
-- Nothing fills these tables while the server's switch for it is off.
-- No table here ever holds a key's value, a private key or a sign-in token.
-- Every time (*_at) is in Unix milliseconds, as in all other tables; the signed
-- messages have seconds.

-- The program on a computer that uses keys for its agents: one per computer.
-- A removed one stays, as history.
CREATE TABLE key_helpers (
  owner_id TEXT NOT NULL,
  machine_id TEXT NOT NULL,
  helper_id TEXT NOT NULL,
  verify_key TEXT NOT NULL,
  statement TEXT NOT NULL,
  signature TEXT NOT NULL,
  state TEXT NOT NULL,
  round BIGINT NOT NULL DEFAULT 1,
  warned TEXT NOT NULL DEFAULT 'no',
  approved_by TEXT NOT NULL DEFAULT '[]',
  unanswered BIGINT NOT NULL DEFAULT 0,
  retry_at BIGINT NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL,
  changed_at BIGINT NOT NULL,
  PRIMARY KEY (owner_id, machine_id)
);

-- What agents asked to use, and how it ended. verify_key is the helper's as it
-- was then: a request outlives its helper. sealed is what only the helper can
-- open, kept no longer than until it fetches it.
CREATE TABLE key_requests (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL,
  machine_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  helper_id TEXT NOT NULL,
  verify_key TEXT NOT NULL,
  request TEXT NOT NULL,
  signature TEXT NOT NULL,
  asked_at BIGINT NOT NULL,
  deadline_at BIGINT NOT NULL,
  state TEXT NOT NULL,
  result TEXT NOT NULL DEFAULT '',
  warned TEXT NOT NULL DEFAULT 'no',
  answered_by TEXT NOT NULL DEFAULT '',
  uses BIGINT NOT NULL DEFAULT 0,
  status BIGINT NOT NULL DEFAULT 0,
  last_report_missing BOOLEAN NOT NULL DEFAULT FALSE,
  sealed TEXT,
  closed_at BIGINT,
  CHECK (sealed IS NULL OR state = 'sent')
);
CREATE INDEX key_requests_machine ON key_requests(owner_id, machine_id);
CREATE INDEX key_requests_deadline ON key_requests(state, deadline_at);

-- Whether the app on a device can show such a request. Older apps can't.
ALTER TABLE devices ADD COLUMN keys BOOLEAN NOT NULL DEFAULT FALSE;
