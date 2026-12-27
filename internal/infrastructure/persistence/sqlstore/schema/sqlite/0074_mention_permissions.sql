-- No backfill: earlier decisions invited to just one artifact. A withdrawn
-- permission overrides even a separate accepted share until the owner allows again.
CREATE TABLE mention_permissions (
  owner_id TEXT NOT NULL,
  person_id TEXT NOT NULL,
  allowed BOOLEAN NOT NULL,
  mention_seq BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (owner_id, person_id)
);
CREATE INDEX mention_permissions_person ON mention_permissions(person_id);

-- triggers (mentionrules.go makes everything below again on an early 0074)
-- Removing somebody and taking a copy back are not here: only the use case
-- knows whether the owner named a person or an address.
CREATE TRIGGER mention_allow_new AFTER INSERT ON mention_permissions
WHEN NEW.allowed BEGIN
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1;
  UPDATE mention_permissions SET mention_seq = (SELECT seq FROM mention_clock WHERE id = 1)
  WHERE owner_id = NEW.owner_id AND person_id = NEW.person_id;
END;

CREATE TRIGGER mention_allow AFTER UPDATE OF allowed ON mention_permissions
WHEN NEW.allowed BEGIN
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1;
  UPDATE mention_permissions SET mention_seq = (SELECT seq FROM mention_clock WHERE id = 1)
  WHERE owner_id = NEW.owner_id AND person_id = NEW.person_id;
END;

CREATE TRIGGER mention_block AFTER INSERT ON share_blocks
BEGIN
  INSERT INTO mention_permissions (owner_id, person_id, allowed) VALUES (NEW.owner_id, NEW.person_id, FALSE)
  ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = FALSE;
END;

CREATE TRIGGER mention_off_new AFTER INSERT ON mention_settings
WHEN NEW.level = 'off' BEGIN
  UPDATE mention_permissions SET allowed = FALSE WHERE owner_id = NEW.owner_id AND allowed;
END;

CREATE TRIGGER mention_off AFTER UPDATE OF level ON mention_settings
WHEN NEW.level = 'off' BEGIN
  UPDATE mention_permissions SET allowed = FALSE WHERE owner_id = NEW.owner_id AND allowed;
END;

CREATE TRIGGER mention_reader_out AFTER UPDATE OF state ON copy_recipients
WHEN NEW.state = 'taken_out' AND OLD.state <> NEW.state BEGIN
  INSERT INTO mention_permissions (owner_id, person_id, allowed)
  SELECT owner_id, NEW.person_id, FALSE FROM copies WHERE id = NEW.copy_id
  ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = FALSE;
END;
