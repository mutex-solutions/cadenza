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

CREATE TRIGGER mention_allow AFTER UPDATE OF state ON mentions
WHEN OLD.state = 'asked' AND NEW.state = 'shared' AND NEW.by_kind = 'agent'
  AND COALESCE((SELECT level FROM mention_settings WHERE owner_id = NEW.owner_id), 'view') <> 'off' BEGIN
  UPDATE mentions SET state = 'refused', excerpt = ''
  WHERE owner_id = NEW.owner_id AND person_id = NEW.person_id AND by_kind = 'agent' AND state = 'asked';
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1;
  INSERT INTO mention_permissions (owner_id, person_id, allowed, mention_seq)
  VALUES (NEW.owner_id, NEW.person_id, TRUE, (SELECT seq FROM mention_clock WHERE id = 1))
  ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = TRUE, mention_seq = excluded.mention_seq;
END;

CREATE TRIGGER mention_remove AFTER UPDATE OF state ON share_people
-- Deleting the artifact closes every membership, not a choice about a person.
WHEN NEW.state = 'removed' AND OLD.state <> NEW.state
  AND NOT EXISTS (SELECT 1 FROM deleted_artifacts WHERE owner_id = NEW.owner_id AND artifact_id = NEW.artifact_id) BEGIN
  INSERT INTO mention_permissions (owner_id, person_id, allowed) VALUES (NEW.owner_id, NEW.person_id, FALSE)
  ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = FALSE;
END;

CREATE TRIGGER mention_block AFTER INSERT ON share_blocks
BEGIN
  INSERT INTO mention_permissions (owner_id, person_id, allowed) VALUES (NEW.owner_id, NEW.person_id, FALSE)
  ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = FALSE;
END;

CREATE TRIGGER mention_take_back AFTER UPDATE OF removed_at ON sent_copies
WHEN NEW.removed_at IS NOT NULL AND OLD.removed_at IS NULL AND NEW.host_id = '' AND NEW.recipient_id <> '' BEGIN
  INSERT INTO mention_permissions (owner_id, person_id, allowed) VALUES (NEW.owner_id, NEW.recipient_id, FALSE)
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
