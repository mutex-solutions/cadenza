-- The same artifact for other people. A row of share_people lets one account
-- open an artifact of another, with a role of its own; without a row in state
-- 'in' nobody but the owner gets in. Nothing is filled in for what was there
-- before: no copy and no page becomes a share by an upgrade.
-- Keep in step with schema/postgres/0070_share_original.sql.
CREATE TABLE share_people (
  owner_id       TEXT NOT NULL,
  artifact_id    TEXT NOT NULL,
  person_id      TEXT NOT NULL,
  role           TEXT NOT NULL,
  state          TEXT NOT NULL,
  came_by        TEXT NOT NULL,
  link_id        TEXT NOT NULL DEFAULT '',
  sent_to_sealed TEXT NOT NULL DEFAULT '',
  ends_at        BIGINT NOT NULL DEFAULT 0,
  owner_set      BIGINT NOT NULL DEFAULT 0,
  agents_off     BIGINT NOT NULL DEFAULT 0,
  created_at     BIGINT NOT NULL,
  accepted_at    BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (artifact_id, person_id)
);
CREATE INDEX share_people_person ON share_people (person_id, created_at);
CREATE INDEX share_people_owner ON share_people (owner_id, artifact_id);

-- A link that lets people in. It is looked up by the fingerprint of its token;
-- its address is kept sealed with the server's key.
CREATE TABLE share_links (
  id             TEXT PRIMARY KEY,
  owner_id       TEXT NOT NULL,
  artifact_id    TEXT NOT NULL,
  name           TEXT NOT NULL DEFAULT '',
  role           TEXT NOT NULL,
  one_person     BIGINT NOT NULL DEFAULT 0,
  token_hash     TEXT NOT NULL UNIQUE,
  address_sealed TEXT NOT NULL,
  sent_to_sealed TEXT NOT NULL DEFAULT '',
  ends_at        BIGINT NOT NULL DEFAULT 0,
  off_at         BIGINT NOT NULL DEFAULT 0,
  deleted_at     BIGINT NOT NULL DEFAULT 0,
  used_by        TEXT NOT NULL DEFAULT '',
  used_at        BIGINT NOT NULL DEFAULT 0,
  created_at     BIGINT NOT NULL
);
CREATE INDEX share_links_artifact ON share_links (owner_id, artifact_id);

-- An original an admin took down: it opens for its owner only.
CREATE TABLE artifact_takedowns (
  artifact_id TEXT PRIMARY KEY,
  owner_id    TEXT NOT NULL,
  at          BIGINT NOT NULL
);

-- Who did what on an artifact. Ids, numbers and fixed words only: never a
-- text, an address or an email. for_person is the human an agent works for.
CREATE TABLE trace (
  seq          INTEGER PRIMARY KEY AUTOINCREMENT,
  owner_id     TEXT NOT NULL,
  artifact_id  TEXT NOT NULL,
  actor_kind   TEXT NOT NULL,
  actor_id     TEXT NOT NULL,
  for_person   TEXT NOT NULL DEFAULT '',
  action       TEXT NOT NULL,
  subject_kind TEXT NOT NULL DEFAULT '',
  subject_id   TEXT NOT NULL DEFAULT '',
  link_id      TEXT NOT NULL DEFAULT '',
  version      BIGINT NOT NULL DEFAULT 0,
  question_no  BIGINT NOT NULL DEFAULT 0,
  role_from    TEXT NOT NULL DEFAULT '',
  role_to      TEXT NOT NULL DEFAULT '',
  at           BIGINT NOT NULL
);
CREATE INDEX trace_artifact ON trace (owner_id, artifact_id, seq);

-- An invited person's own read mark and star, apart from the owner's.
CREATE TABLE member_marks (
  owner_id    TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  person_id   TEXT NOT NULL,
  read_at     BIGINT NOT NULL DEFAULT 0,
  starred_at  BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (artifact_id, person_id)
);
CREATE INDEX member_marks_person ON member_marks (person_id);

-- What an invited person added to an owner's artifacts in a day.
CREATE TABLE member_usage (
  owner_id  TEXT NOT NULL,
  person_id TEXT NOT NULL,
  day       TEXT NOT NULL,
  bytes     BIGINT NOT NULL DEFAULT 0,
  versions  BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (owner_id, person_id, day)
);

-- Who wrote it, when it was not the owner or the owner's agent ('').
ALTER TABLE posts ADD COLUMN author_id TEXT NOT NULL DEFAULT '';
ALTER TABLE posts ADD COLUMN author_agent TEXT NOT NULL DEFAULT '';
ALTER TABLE replies ADD COLUMN author_id TEXT NOT NULL DEFAULT '';
ALTER TABLE replies ADD COLUMN author_agent TEXT NOT NULL DEFAULT '';

-- A send id is unique for each author: two people's retries never meet.
CREATE TABLE answer_receipts_by_author (
  owner_id    TEXT NOT NULL,
  send_id     TEXT NOT NULL,
  thread_id   TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  result      TEXT NOT NULL,
  created_at  BIGINT NOT NULL,
  author_id   TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (owner_id, author_id, send_id)
);
INSERT INTO answer_receipts_by_author (owner_id, send_id, thread_id, fingerprint, result, created_at)
SELECT owner_id, send_id, thread_id, fingerprint, result, created_at FROM answer_receipts;
DROP TABLE answer_receipts;
ALTER TABLE answer_receipts_by_author RENAME TO answer_receipts;
CREATE INDEX answer_receipts_thread ON answer_receipts (owner_id, thread_id);

-- A copy by link: used_by is for a link for one person; everybody who
-- accepted has a row in copy_recipients.
ALTER TABLE copies ADD COLUMN one_person BIGINT NOT NULL DEFAULT 0;
ALTER TABLE copies ADD COLUMN used_by TEXT NOT NULL DEFAULT '';
ALTER TABLE copies ADD COLUMN used_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE copies ADD COLUMN token_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE copies ADD COLUMN address_sealed TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX copies_token ON copies (token_hash) WHERE token_hash <> '';
ALTER TABLE copy_recipients ADD COLUMN accepted_at BIGINT NOT NULL DEFAULT 0;
CREATE INDEX copy_readers ON copy_recipients (copy_id, accepted_at, person_id);
ALTER TABLE sent_copies ADD COLUMN accepted_at BIGINT NOT NULL DEFAULT 0;
