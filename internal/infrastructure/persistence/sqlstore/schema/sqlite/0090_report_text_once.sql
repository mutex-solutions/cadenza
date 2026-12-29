-- The text of a reported page is kept once a version, with the first report
-- about it: a later one has that report's id here and no text of its own.
-- Reports from before keep theirs.
-- Keep in step with schema/postgres/0090_report_text_once.sql.
ALTER TABLE reports ADD COLUMN text_from TEXT NOT NULL DEFAULT '';
CREATE INDEX reports_with_text ON reports (page_start, shown_version, shown_at, created_at, id) WHERE text_from = '' AND shown_version > 0;
