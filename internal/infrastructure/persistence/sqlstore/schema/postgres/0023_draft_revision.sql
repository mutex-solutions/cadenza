-- Canvas drafts carry a revision that advances on every save, so a publish
-- can detect a save even when both happen in the same millisecond.
ALTER TABLE drafts ADD COLUMN revision BIGINT NOT NULL DEFAULT 1;
