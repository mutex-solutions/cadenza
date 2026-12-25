-- A canvas that saves itself: a live draft is the text now, and the server
-- keeps it as a version by itself. kept_revision is the revision last kept;
-- equal to revision, nothing waits. Drafts from before are not live, so
-- nothing of them is ever kept. Keep in step with
-- schema/postgres/0059_live_drafts.sql.
ALTER TABLE drafts ADD COLUMN live BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE drafts ADD COLUMN kept_revision BIGINT NOT NULL DEFAULT 0;
