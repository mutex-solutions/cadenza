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

CREATE FUNCTION mention_allow() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM mention_settings WHERE owner_id = NEW.owner_id AND level = 'off') THEN
    RETURN NULL;
  END IF;
  UPDATE mentions SET state = 'refused', excerpt = ''
  WHERE owner_id = NEW.owner_id AND person_id = NEW.person_id AND by_kind = 'agent' AND state = 'asked';
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1;
  INSERT INTO mention_permissions (owner_id, person_id, allowed, mention_seq)
  VALUES (NEW.owner_id, NEW.person_id, TRUE, (SELECT seq FROM mention_clock WHERE id = 1))
  ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = TRUE, mention_seq = excluded.mention_seq;
  RETURN NULL;
END;
$$;
-- Take the clock at commit, like an acceptance.
CREATE CONSTRAINT TRIGGER mention_allow AFTER UPDATE OF state ON mentions
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW WHEN (OLD.state = 'asked' AND NEW.state = 'shared' AND NEW.by_kind = 'agent') EXECUTE FUNCTION mention_allow();

CREATE FUNCTION mention_remove() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  -- Deleting the artifact closes every membership, not a choice about a person.
  IF TG_TABLE_NAME = 'share_people' THEN
    IF EXISTS (SELECT 1 FROM deleted_artifacts WHERE owner_id = NEW.owner_id AND artifact_id = NEW.artifact_id) THEN
      RETURN NULL;
    END IF;
  END IF;
  INSERT INTO mention_permissions (owner_id, person_id, allowed) VALUES (NEW.owner_id, NEW.person_id, FALSE)
  ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = FALSE;
  RETURN NULL;
END;
$$;
CREATE TRIGGER mention_remove AFTER UPDATE OF state ON share_people
FOR EACH ROW WHEN (NEW.state = 'removed' AND OLD.state <> NEW.state) EXECUTE FUNCTION mention_remove();

CREATE TRIGGER mention_block AFTER INSERT ON share_blocks
FOR EACH ROW EXECUTE FUNCTION mention_remove();

CREATE FUNCTION mention_take_back() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO mention_permissions (owner_id, person_id, allowed) VALUES (NEW.owner_id, NEW.recipient_id, FALSE)
  ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = FALSE;
  RETURN NULL;
END;
$$;
CREATE TRIGGER mention_take_back AFTER UPDATE OF removed_at ON sent_copies
FOR EACH ROW WHEN (NEW.removed_at IS NOT NULL AND OLD.removed_at IS NULL AND NEW.host_id = '' AND NEW.recipient_id <> '') EXECUTE FUNCTION mention_take_back();

CREATE FUNCTION mention_off() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  UPDATE mention_permissions SET allowed = FALSE WHERE owner_id = NEW.owner_id AND allowed;
  RETURN NULL;
END;
$$;
CREATE TRIGGER mention_off AFTER INSERT OR UPDATE OF level ON mention_settings
FOR EACH ROW WHEN (NEW.level = 'off') EXECUTE FUNCTION mention_off();

CREATE FUNCTION mention_reader_out() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO mention_permissions (owner_id, person_id, allowed)
  SELECT owner_id, NEW.person_id, FALSE FROM copies WHERE id = NEW.copy_id
  ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = FALSE;
  RETURN NULL;
END;
$$;
CREATE TRIGGER mention_reader_out AFTER UPDATE OF state ON copy_recipients
FOR EACH ROW WHEN (NEW.state = 'taken_out' AND OLD.state <> NEW.state) EXECUTE FUNCTION mention_reader_out();
