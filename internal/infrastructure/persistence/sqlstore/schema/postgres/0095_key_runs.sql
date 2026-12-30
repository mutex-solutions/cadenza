-- Old requests cannot be picked up by a new computer. Already closed
-- requests keep their original retention deadline.
UPDATE key_requests SET state = 'closed', result = 'upgraded', sealed = NULL,
  closed_at = CAST(EXTRACT(EPOCH FROM CURRENT_TIMESTAMP) * 1000 AS BIGINT) WHERE state <> 'closed';
ALTER TABLE key_requests ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE key_requests ADD COLUMN method TEXT NOT NULL DEFAULT '';
ALTER TABLE key_requests ADD COLUMN site TEXT NOT NULL DEFAULT '';
-- Ordered descriptors only: name, kind and label.
ALTER TABLE key_requests ADD COLUMN fields TEXT NOT NULL DEFAULT '[]';
ALTER TABLE key_requests ADD COLUMN submit TEXT NOT NULL DEFAULT '';
ALTER TABLE key_requests ADD COLUMN duration BIGINT NOT NULL DEFAULT 0;
ALTER TABLE key_requests ADD COLUMN expires_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE key_requests ADD COLUMN given_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE key_requests ADD COLUMN picked_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE key_requests ADD COLUMN polled_at BIGINT NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX key_requests_slot ON key_requests(owner_id, session_id, name)
  WHERE state <> 'closed' AND name <> '';

-- One row per authorized attempt, including those without retained text.
-- A late report changes this row, never the request's closed_at.
CREATE UNIQUE INDEX key_requests_owner ON key_requests(owner_id, id);
CREATE TABLE key_runs (
  owner_id TEXT NOT NULL,
  request_id TEXT NOT NULL,
  attempt BIGINT NOT NULL CHECK (attempt > 0),
  kind TEXT NOT NULL,
  command TEXT NOT NULL DEFAULT '',
  authorized_at BIGINT NOT NULL,
  reported_at BIGINT NOT NULL DEFAULT 0,
  launched BOOLEAN NOT NULL DEFAULT FALSE,
  result TEXT NOT NULL DEFAULT 'unknown',
  code BIGINT NOT NULL DEFAULT 0,
  reason TEXT NOT NULL DEFAULT '',
  page TEXT NOT NULL DEFAULT '',
  submitted BOOLEAN NOT NULL DEFAULT FALSE,
  PRIMARY KEY (owner_id, request_id, attempt),
  FOREIGN KEY (owner_id, request_id) REFERENCES key_requests(owner_id, id) ON DELETE CASCADE
);

-- An identity its owner removed never pairs again, whichever computer shows
-- it and whatever pairs after it.
CREATE TABLE key_removed_helpers (
  owner_id TEXT NOT NULL,
  verify_key TEXT NOT NULL,
  removed_at BIGINT NOT NULL,
  PRIMARY KEY (owner_id, verify_key)
);
INSERT INTO key_removed_helpers (owner_id, verify_key, removed_at)
  SELECT owner_id, verify_key, MAX(changed_at) FROM key_helpers WHERE state = 'removed' GROUP BY owner_id, verify_key;

-- Nothing reads or writes these any more.
ALTER TABLE key_helpers DROP COLUMN warned;
ALTER TABLE key_helpers DROP COLUMN unanswered;
ALTER TABLE key_helpers DROP COLUMN retry_at;
ALTER TABLE key_requests DROP COLUMN warned;
ALTER TABLE key_requests DROP COLUMN uses;
ALTER TABLE key_requests DROP COLUMN status;
ALTER TABLE key_requests DROP COLUMN last_report_missing;
