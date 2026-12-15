-- Who can read what (ADR-0001): the access level, each artifact's rule and
-- Hidden flag, grants, access requests and mutes; plus who made each thread
-- and which files belong to it, which the checks need. Keep in step with
-- schema/sqlite/0004_permission.sql.

-- Revoking a session is final: the same agent session id starts a new
-- session afterwards, so only live sessions are unique per agent session id.
ALTER TABLE agent_sessions DROP CONSTRAINT agent_sessions_machine_id_agent_external_id_key;
CREATE UNIQUE INDEX agent_sessions_live ON agent_sessions (machine_id, agent, external_id) WHERE revoked_at IS NULL;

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
CREATE UNIQUE INDEX access_requests_one_open ON access_requests (owner_id, session_id, artifact_id) WHERE status = 'open';
-- One row per machine, locked by every new request on it, so concurrent
-- requests can't both pass the limits (R70).
CREATE TABLE request_locks (
  owner_id   TEXT NOT NULL,
  machine_id TEXT NOT NULL,
  PRIMARY KEY (owner_id, machine_id)
);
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

-- Which agent session posted each file first. An agent may post a stored file
-- only if it posted it first or can read a thread that has it, so knowing a
-- hash is not enough to copy someone else's file into its own thread.
CREATE TABLE file_uploads (
  owner_id   TEXT NOT NULL,
  sha256     TEXT NOT NULL,
  session_id TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  PRIMARY KEY (owner_id, sha256, session_id)
);

-- The back-fill below reads JSON columns written as text. A value that is
-- empty or not valid JSON is skipped rather than failing the migration
-- (SQLite's back-fill uses json_valid the same way).
CREATE FUNCTION pg_temp.cadenza_try_jsonb(t TEXT) RETURNS JSONB LANGUAGE plpgsql IMMUTABLE AS $$
BEGIN
  IF t IS NULL OR t = '' THEN
    RETURN NULL;
  END IF;
  RETURN t::jsonb;
EXCEPTION WHEN others THEN
  RETURN NULL;
END
$$;

-- Files already posted: attachments (a file, or a template's files and
-- previews anywhere in its data) and the owner's replies.
INSERT INTO artifact_files (owner_id, sha256, thread_id)
SELECT DISTINCT p.owner_id, h.sha, p.thread_id
FROM attachments a
JOIN posts p ON p.id = a.post_id
CROSS JOIN LATERAL (VALUES (pg_temp.cadenza_try_jsonb(a.file)), (pg_temp.cadenza_try_jsonb(a.data))) AS docs(doc)
CROSS JOIN LATERAL (
  SELECT jsonb_path_query(docs.doc, 'lax $.**.sha256') #>> '{}' AS sha
  UNION ALL
  SELECT jsonb_path_query(docs.doc, 'lax $.**.preview_sha256') #>> '{}'
) AS h
WHERE h.sha <> ''
ON CONFLICT DO NOTHING;

INSERT INTO artifact_files (owner_id, sha256, thread_id)
SELECT DISTINCT r.owner_id, h.sha, r.thread_id
FROM replies r
CROSS JOIN LATERAL (
  SELECT jsonb_path_query(pg_temp.cadenza_try_jsonb(r.files), 'lax $.**.sha256') #>> '{}' AS sha
  UNION ALL
  SELECT jsonb_path_query(pg_temp.cadenza_try_jsonb(r.files), 'lax $.**.preview_sha256') #>> '{}'
) AS h
WHERE h.sha <> ''
ON CONFLICT DO NOTHING;


DROP FUNCTION pg_temp.cadenza_try_jsonb(TEXT);
