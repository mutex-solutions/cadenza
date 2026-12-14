-- Who can read what (ADR-0001): the access level, each artifact's rule and
-- Hidden flag, grants, access requests and mutes; plus who made each thread
-- and which files belong to it, which the checks need. Keep in step with
-- schema/postgres/0003_permission.sql.

-- Who made the thread: an agent, or (from v0.2) the owner (ADR-0002).
ALTER TABLE threads ADD COLUMN author TEXT NOT NULL DEFAULT 'agent';

CREATE TABLE access_levels (
  owner_id   TEXT PRIMARY KEY,
  level      BIGINT NOT NULL,
  updated_at BIGINT NOT NULL
);

-- Only artifacts whose setting differs from the default (follow the level,
-- listed) have a row.
CREATE TABLE artifact_access (
  owner_id    TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  rule        TEXT NOT NULL,
  machine_id  TEXT NOT NULL,
  hidden      BIGINT NOT NULL,
  updated_at  BIGINT NOT NULL,
  PRIMARY KEY (owner_id, artifact_id)
);

CREATE TABLE grants (
  id          TEXT PRIMARY KEY,
  owner_id    TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  scope       TEXT NOT NULL,
  subject_id  TEXT NOT NULL,
  origin      TEXT NOT NULL,
  request_id  TEXT NOT NULL,
  created_at  BIGINT NOT NULL,
  UNIQUE (owner_id, artifact_id, scope, subject_id)
);
CREATE INDEX grants_subject ON grants (owner_id, subject_id);

CREATE TABLE access_requests (
  id          TEXT PRIMARY KEY,
  owner_id    TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  session_id  TEXT NOT NULL,
  machine_id  TEXT NOT NULL,
  reason      TEXT NOT NULL,
  status      TEXT NOT NULL,
  created_at  BIGINT NOT NULL,
  expires_at  BIGINT NOT NULL,
  decided_at  BIGINT
);
-- One open request per session and artifact (R10); repeats merge into it.
CREATE UNIQUE INDEX access_requests_one_open ON access_requests (session_id, artifact_id) WHERE status = 'open';
CREATE INDEX access_requests_machine ON access_requests (machine_id, status, expires_at);
CREATE INDEX access_requests_owner ON access_requests (owner_id, status, created_at);
CREATE INDEX access_requests_artifact ON access_requests (artifact_id, machine_id, status);

CREATE TABLE mutes (
  id         TEXT PRIMARY KEY,
  owner_id   TEXT NOT NULL,
  scope      TEXT NOT NULL,
  subject_id TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  UNIQUE (owner_id, scope, subject_id)
);

-- Which thread each stored file belongs to, so a download link is signed
-- only for an agent that can read one of those threads (R23).
CREATE TABLE artifact_files (
  owner_id  TEXT NOT NULL,
  sha256    TEXT NOT NULL,
  thread_id TEXT NOT NULL,
  PRIMARY KEY (owner_id, sha256, thread_id)
);

-- Files already posted: attachments (a file, or a template's files and
-- previews anywhere in its data) and the owner's replies.
INSERT OR IGNORE INTO artifact_files (owner_id, sha256, thread_id)
SELECT p.owner_id, j.value, p.thread_id
FROM attachments a JOIN posts p ON p.id = a.post_id, json_tree(a.file) j
WHERE a.file <> '' AND json_valid(a.file) AND j.key IN ('sha256', 'preview_sha256') AND j.type = 'text' AND j.value <> '';

INSERT OR IGNORE INTO artifact_files (owner_id, sha256, thread_id)
SELECT p.owner_id, j.value, p.thread_id
FROM attachments a JOIN posts p ON p.id = a.post_id, json_tree(a.data) j
WHERE a.data <> '' AND json_valid(a.data) AND j.key IN ('sha256', 'preview_sha256') AND j.type = 'text' AND j.value <> '';

INSERT OR IGNORE INTO artifact_files (owner_id, sha256, thread_id)
SELECT r.owner_id, j.value, r.thread_id
FROM replies r, json_tree(r.files) j
WHERE r.files <> '' AND json_valid(r.files) AND j.key IN ('sha256', 'preview_sha256') AND j.type = 'text' AND j.value <> '';
