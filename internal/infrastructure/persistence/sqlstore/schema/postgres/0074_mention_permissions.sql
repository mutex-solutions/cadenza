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
CREATE FUNCTION mention_allow() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE stamp BIGINT;
BEGIN
  UPDATE mention_clock SET seq = seq + 1 WHERE id = 1 RETURNING seq INTO stamp;
  UPDATE mention_permissions SET mention_seq = stamp WHERE owner_id = NEW.owner_id AND person_id = NEW.person_id;
  RETURN NULL;
END;
$$;
-- Take the clock at commit, like an acceptance.
CREATE CONSTRAINT TRIGGER mention_allow AFTER INSERT OR UPDATE OF allowed ON mention_permissions
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.allowed) EXECUTE FUNCTION mention_allow();

CREATE FUNCTION mention_block() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO mention_permissions (owner_id, person_id, allowed) VALUES (NEW.owner_id, NEW.person_id, FALSE)
  ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = FALSE;
  RETURN NULL;
END;
$$;
CREATE TRIGGER mention_block AFTER INSERT ON share_blocks
FOR EACH ROW EXECUTE FUNCTION mention_block();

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
