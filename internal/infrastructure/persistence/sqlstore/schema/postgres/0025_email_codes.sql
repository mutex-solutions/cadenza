-- Email sign-in and owner setup by email: one email carries a 6-digit code
-- and, for a browser, a link, both for one request (an attempt). The client
-- that asked holds the attempt id; only its hash is stored. The code is
-- stored as an HMAC keyed by the attempt id, so a copy of this table can't be
-- used to find the codes. binding_hash is the browser's sign-in cookie, or
-- the phone app's own key, that asked. tries counts the codes checked against
-- the attempt, before each check, and caps them; used_at ends the attempt for
-- the code and the link alike (used, replaced by a newer one, or locked).
CREATE TABLE email_codes (
  attempt_hash TEXT PRIMARY KEY,
  link_hash    TEXT NOT NULL UNIQUE,
  purpose      TEXT NOT NULL,
  email        TEXT NOT NULL,
  owner_id     TEXT NOT NULL,
  code_hash    TEXT NOT NULL,
  binding_hash TEXT NOT NULL,
  data         TEXT NOT NULL,
  created_at   BIGINT NOT NULL,
  expires_at   BIGINT NOT NULL,
  tries        BIGINT NOT NULL DEFAULT 0,
  used_at      BIGINT
);
-- At most one live attempt per address, purpose and client: two requests at
-- once can't both leave a working code.
CREATE UNIQUE INDEX email_codes_live ON email_codes (email, purpose, binding_hash) WHERE used_at IS NULL;
CREATE INDEX email_codes_expires ON email_codes (expires_at);

-- Per address and purpose, whether or not the address has an account: how
-- many emails went out in the current window, and wrong codes with their
-- escalating lockout of the code (the link keeps working). Kept in the
-- database so a restart or a flood of other addresses can't reset them.
CREATE TABLE email_code_guards (
  email        TEXT NOT NULL,
  purpose      TEXT NOT NULL,
  sent         BIGINT NOT NULL,
  sent_since   BIGINT NOT NULL,
  failures     BIGINT NOT NULL,
  failed_since BIGINT NOT NULL,
  lockouts     BIGINT NOT NULL,
  locked_until BIGINT NOT NULL,
  PRIMARY KEY (email, purpose)
);
