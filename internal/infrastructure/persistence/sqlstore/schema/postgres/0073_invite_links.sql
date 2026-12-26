-- A link grants places, never an email address or an admin role.
CREATE TABLE invite_links (
  id TEXT PRIMARY KEY,
  token_hash TEXT NOT NULL UNIQUE,
  invited_by TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  created_at BIGINT NOT NULL,
  expires_at BIGINT NOT NULL,
  people BIGINT NOT NULL CHECK (people > 0),
  used BIGINT NOT NULL DEFAULT 0,
  ended BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX invite_links_daily ON invite_links (invited_by, created_at);

-- Removing an account forgets its identity but does not reopen its place.
CREATE TABLE invite_joins (
  link_id TEXT NOT NULL REFERENCES invite_links(id) ON DELETE CASCADE,
  place BIGINT NOT NULL,
  member_id TEXT NOT NULL UNIQUE REFERENCES accounts(id) ON DELETE CASCADE,
  PRIMARY KEY (link_id, place)
);

-- Changes to the inputs of SharedInboxSQL invalidate the saved first page.
-- Keep in step with schema/sqlite/0073_invite_links.sql. The first change creates
-- the counter, so restores can load it just like any other row.
CREATE TABLE shared_revision (
  id TEXT PRIMARY KEY,
  revision BIGINT NOT NULL
);

-- Take the counter lock at commit, after the ordinary write locks.
CREATE FUNCTION shared_revision_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
  RETURN NULL;
END $$;

CREATE CONSTRAINT TRIGGER shared_revision_copies AFTER INSERT OR UPDATE OR DELETE ON copies
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION shared_revision_change();
CREATE CONSTRAINT TRIGGER shared_revision_copy_recipients AFTER INSERT OR UPDATE OR DELETE ON copy_recipients
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION shared_revision_change();
CREATE CONSTRAINT TRIGGER shared_revision_reports AFTER INSERT OR UPDATE OR DELETE ON reports
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION shared_revision_change();
CREATE CONSTRAINT TRIGGER shared_revision_accounts AFTER INSERT OR UPDATE OR DELETE ON accounts
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION shared_revision_change();
