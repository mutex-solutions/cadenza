-- Reports, takedowns and accepted terms (H1, the hosted launch). Keep in
-- step with schema/postgres/0007_legal.sql.

-- A takedown notice or abuse report about one address on this server, and
-- the operator's decision. Content is down while status is disabled,
-- countered or upheld.
CREATE TABLE reports (
  id                TEXT PRIMARY KEY,
  reason            TEXT NOT NULL,
  path              TEXT NOT NULL,
  name              TEXT NOT NULL,
  email             TEXT NOT NULL,
  details           TEXT NOT NULL,
  signature         TEXT NOT NULL DEFAULT '',
  status            TEXT NOT NULL,
  note              TEXT NOT NULL DEFAULT '',
  created_at        BIGINT NOT NULL,
  decided_at        BIGINT,
  counter_name      TEXT NOT NULL DEFAULT '',
  counter_email     TEXT NOT NULL DEFAULT '',
  counter_address   TEXT NOT NULL DEFAULT '',
  counter_details   TEXT NOT NULL DEFAULT '',
  counter_signature TEXT NOT NULL DEFAULT '',
  counter_at        BIGINT,
  restore_after     BIGINT
);
CREATE INDEX reports_by_status ON reports (status);
CREATE INDEX reports_by_created ON reports (created_at);

-- Which version of the terms each person accepted, and when. The owner is
-- "owner"; accounts use their ids.
CREATE TABLE terms_acceptances (
  subject     TEXT NOT NULL,
  version     TEXT NOT NULL,
  accepted_at BIGINT NOT NULL,
  PRIMARY KEY (subject, version)
);
