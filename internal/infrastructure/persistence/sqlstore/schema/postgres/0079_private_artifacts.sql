-- Whether an artifact is hidden from agents, kept on the artifact itself, so
-- an agent's list reads only what it shows, however many private notes stand
-- beside it. Only a grant, a rule for its computer or having made it opens a
-- hidden one. Triggers keep it right whatever writes the setting; the access
-- check still decides each artifact an agent is shown.
-- Keep in step with schema/sqlite/0079_private_artifacts.sql.
ALTER TABLE threads ADD COLUMN agents_hidden BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE threads SET agents_hidden = TRUE WHERE EXISTS (SELECT 1 FROM artifact_access a
  WHERE a.owner_id = threads.owner_id AND a.artifact_id = threads.id AND a.hidden <> 0 AND a.rule <> 'agents');

CREATE INDEX threads_agents_page ON threads (owner_id, updated_at DESC, id) WHERE NOT agents_hidden AND NOT unpublished;
CREATE INDEX artifact_access_machine ON artifact_access (owner_id, machine_id) WHERE rule = 'machine';

CREATE FUNCTION artifact_access_marks() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    UPDATE threads SET agents_hidden = FALSE WHERE id = OLD.artifact_id AND owner_id = OLD.owner_id;
  ELSE
    UPDATE threads SET agents_hidden = (NEW.hidden <> 0 AND NEW.rule <> 'agents') WHERE id = NEW.artifact_id AND owner_id = NEW.owner_id;
  END IF;
  RETURN NULL;
END $$;

CREATE TRIGGER artifact_access_hides AFTER INSERT ON artifact_access
FOR EACH ROW WHEN (NEW.hidden <> 0 AND NEW.rule <> 'agents') EXECUTE FUNCTION artifact_access_marks();

CREATE TRIGGER artifact_access_changes AFTER UPDATE OF hidden, rule ON artifact_access
FOR EACH ROW WHEN ((OLD.hidden <> 0 AND OLD.rule <> 'agents') <> (NEW.hidden <> 0 AND NEW.rule <> 'agents')) EXECUTE FUNCTION artifact_access_marks();

CREATE TRIGGER artifact_access_shows AFTER DELETE ON artifact_access
FOR EACH ROW WHEN (OLD.hidden <> 0 AND OLD.rule <> 'agents') EXECUTE FUNCTION artifact_access_marks();
