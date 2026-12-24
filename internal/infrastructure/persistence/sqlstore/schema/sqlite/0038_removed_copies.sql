-- The sweep finds removed copies that still have content by age, without
-- reading the others. Keep in step with schema/postgres/0038_removed_copies.sql.
CREATE INDEX copies_removed ON copies (removed_at) WHERE removed_at IS NOT NULL AND content <> '{}';
