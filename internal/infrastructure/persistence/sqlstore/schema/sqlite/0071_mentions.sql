-- No backfill: a word written before this upgrade is not an invitation.
CREATE TABLE mention_settings (
  owner_id TEXT PRIMARY KEY,
  level TEXT NOT NULL,
  updated_at BIGINT NOT NULL
);

-- One committed order for name changes and acceptances. Unlike a serial
-- number or a timestamp, an uncommitted change cannot precede a visible one.
CREATE TABLE mention_clock (
  id BIGINT PRIMARY KEY CHECK (id = 1),
  seq BIGINT NOT NULL
);
INSERT INTO mention_clock (id, seq) VALUES (1, 1);

CREATE TABLE mention_names (
  owner_id TEXT PRIMARY KEY,
  handle_text TEXT NOT NULL,
  seq BIGINT NOT NULL DEFAULT 0
);
-- Existing names predate every job. A display edit is not a new assignment.
INSERT INTO mention_names (owner_id, handle_text)
SELECT owner_id, handle FROM share_profiles WHERE handle <> '';

ALTER TABLE share_people ADD COLUMN mention_seq BIGINT NOT NULL DEFAULT 0;
ALTER TABLE copy_recipients ADD COLUMN mention_seq BIGINT NOT NULL DEFAULT 0;
ALTER TABLE drafts ADD COLUMN mention_seq BIGINT NOT NULL DEFAULT -1;

CREATE TABLE mention_asks (
  seq INTEGER PRIMARY KEY AUTOINCREMENT,
  owner_id TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  first_place TEXT NOT NULL,
  by_kind TEXT NOT NULL,
  by_id TEXT NOT NULL,
  handle_text TEXT NOT NULL,
  excerpt TEXT NOT NULL,
  name_seq BIGINT NOT NULL,
  level_at_save TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  pending BOOLEAN NOT NULL DEFAULT TRUE,
  already_in BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX mention_pending ON mention_asks(pending, seq);
CREATE INDEX mention_age ON mention_asks(created_at);
CREATE INDEX mention_artifact ON mention_asks(owner_id, artifact_id, handle_text, pending, seq);

CREATE TABLE mentions (
  owner_id TEXT NOT NULL,
  artifact_id TEXT NOT NULL,
  person_id TEXT NOT NULL,
  first_place TEXT NOT NULL,
  by_kind TEXT NOT NULL,
  by_id TEXT NOT NULL,
  handle_text TEXT NOT NULL,
  excerpt TEXT NOT NULL,
  state TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  invited_at BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (artifact_id, person_id)
);
CREATE INDEX mentions_owner ON mentions(owner_id, artifact_id);
CREATE INDEX mentions_person ON mentions(person_id);

CREATE TRIGGER mention_names_mention_new AFTER INSERT ON mention_names BEGIN
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1;
  UPDATE mention_names SET seq = (SELECT seq FROM mention_clock WHERE id = 1)
  WHERE owner_id = NEW.owner_id;
END;

CREATE TRIGGER mention_names_mention_changed AFTER UPDATE OF handle_text ON mention_names
WHEN OLD.handle_text <> NEW.handle_text BEGIN
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1;
  UPDATE mention_names SET seq = (SELECT seq FROM mention_clock WHERE id = 1)
  WHERE owner_id = NEW.owner_id;
END;

CREATE TRIGGER share_people_mention_new AFTER INSERT ON share_people
WHEN NEW.state = 'in' BEGIN
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1;
  UPDATE share_people SET mention_seq = (SELECT seq FROM mention_clock WHERE id = 1)
  WHERE artifact_id = NEW.artifact_id AND person_id = NEW.person_id;
END;

CREATE TRIGGER share_people_mention_changed AFTER UPDATE OF state ON share_people
WHEN NEW.state = 'in' AND OLD.state <> NEW.state BEGIN
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1;
  UPDATE share_people SET mention_seq = (SELECT seq FROM mention_clock WHERE id = 1)
  WHERE artifact_id = NEW.artifact_id AND person_id = NEW.person_id;
END;

CREATE TRIGGER copy_recipients_mention_new AFTER INSERT ON copy_recipients
WHEN NEW.state = 'accepted' BEGIN
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1;
  UPDATE copy_recipients SET mention_seq = (SELECT seq FROM mention_clock WHERE id = 1)
  WHERE copy_id = NEW.copy_id AND person_id = NEW.person_id;
END;

CREATE TRIGGER copy_recipients_mention_changed AFTER UPDATE OF state ON copy_recipients
WHEN NEW.state = 'accepted' AND OLD.state <> NEW.state BEGIN
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1;
  UPDATE copy_recipients SET mention_seq = (SELECT seq FROM mention_clock WHERE id = 1)
  WHERE copy_id = NEW.copy_id AND person_id = NEW.person_id;
END;
