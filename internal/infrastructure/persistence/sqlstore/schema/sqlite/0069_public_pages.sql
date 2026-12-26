-- A public page can have an end (ends_at) and a switch (off_at); 0 is never
-- and on, which every page from before gets. The host's row decides who gets
-- in; the sender's row keeps what its list shows, with a name that never
-- leaves this server. sync_paused: Keep up to date waits for the owner.
-- Keep in step with schema/postgres/0069_public_pages.sql.
ALTER TABLE copies ADD COLUMN ends_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE copies ADD COLUMN off_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE sent_copies ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE sent_copies ADD COLUMN ends_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE sent_copies ADD COLUMN off_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE sent_copies ADD COLUMN sync_paused BIGINT NOT NULL DEFAULT 0;

-- Only an account with the invited address may take the invite. Invites from
-- before keep their rule: whoever has the link.
ALTER TABLE share_invites ADD COLUMN email_only BIGINT NOT NULL DEFAULT 0;

-- Public pages somebody here was told about: they are in that person's Shared
-- with you, under the same states as a copy (copy_recipients). told_at is when
-- they were first told by @name, 0 when only by an email address.
CREATE TABLE shared_pages (
  copy_id    TEXT NOT NULL,
  person_id  TEXT NOT NULL,
  from_id    TEXT NOT NULL,
  state      TEXT NOT NULL,
  prev_state TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  updated_at BIGINT NOT NULL,
  told_at    BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (copy_id, person_id)
);
CREATE INDEX shared_pages_person ON shared_pages (person_id, created_at);
CREATE INDEX shared_pages_from ON shared_pages (from_id, told_at);
