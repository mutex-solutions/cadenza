-- The versions of the owner's blocks a template was made with, as JSON:
-- {"day-card":1}. Empty: none, or a template from before that doesn't say.
-- Keep in step with schema/postgres/0078_template_blocks.sql.
ALTER TABLE templates ADD COLUMN blocks TEXT NOT NULL DEFAULT '';
