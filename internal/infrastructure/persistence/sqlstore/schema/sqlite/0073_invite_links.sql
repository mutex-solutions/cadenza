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
-- Keep in step with schema/postgres/0073_invite_links.sql. The first change creates
-- the counter, so restores can load it just like any other row.
CREATE TABLE shared_revision (
  id TEXT PRIMARY KEY,
  revision BIGINT NOT NULL
);

CREATE TRIGGER shared_revision_copies_insert AFTER INSERT ON copies BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_copies_update AFTER UPDATE ON copies BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_copies_delete AFTER DELETE ON copies BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_copy_recipients_insert AFTER INSERT ON copy_recipients BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_copy_recipients_update AFTER UPDATE ON copy_recipients BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_copy_recipients_delete AFTER DELETE ON copy_recipients BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_reports_insert AFTER INSERT ON reports BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_reports_update AFTER UPDATE ON reports BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_reports_delete AFTER DELETE ON reports BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_accounts_insert AFTER INSERT ON accounts BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_accounts_update AFTER UPDATE ON accounts BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
CREATE TRIGGER shared_revision_accounts_delete AFTER DELETE ON accounts BEGIN
  INSERT INTO shared_revision (id, revision) VALUES ('copies', 1)
  ON CONFLICT (id) DO UPDATE SET revision = shared_revision.revision + 1;
END;
