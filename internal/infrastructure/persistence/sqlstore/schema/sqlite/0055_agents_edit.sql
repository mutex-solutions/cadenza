-- What the owner's agents may edit without asking: 'own' (only what the
-- session made) or 'each_other' (any agent's work the session can read).
-- Keep in step with schema/postgres/0055_agents_edit.sql.
ALTER TABLE access_levels ADD COLUMN agents_edit TEXT NOT NULL DEFAULT 'own';
