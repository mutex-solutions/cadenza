-- Email sign-in and owner setup by email: one email carries a 6-digit code
-- and a link, both for one request (an attempt). The client that asked holds
-- the attempt id; only its hash is stored. The code is stored as an HMAC
-- keyed by the attempt id, so a copy of this table can't be used to find
-- the codes. tries counts the codes checked against the attempt, before each
-- check, and caps them; used_at ends the attempt for the code and the link
-- alike (used, replaced by a newer code, or locked).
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
CREATE INDEX email_codes_email ON email_codes (email, purpose);
CREATE INDEX email_codes_expires ON email_codes (expires_at);
