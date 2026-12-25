-- What a report was about when it arrived: its title, summary, version and
-- since when the page showed that version. seen_version is the older version
-- the reporter had open, 0 when it was the one kept here or they didn't say.
-- Reports from before keep only the address, with version 0. The title, text
-- and version of a copy sent to a person are in account_reports.snapshot.
-- Keep in step with schema/postgres/0059_report_shown.sql.
ALTER TABLE reports ADD COLUMN shown_title TEXT NOT NULL DEFAULT '';
ALTER TABLE reports ADD COLUMN shown_summary TEXT NOT NULL DEFAULT '';
ALTER TABLE reports ADD COLUMN shown_version BIGINT NOT NULL DEFAULT 0;
ALTER TABLE reports ADD COLUMN shown_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE reports ADD COLUMN seen_version BIGINT NOT NULL DEFAULT 0;
ALTER TABLE account_reports ADD COLUMN shown_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE account_reports ADD COLUMN seen_version BIGINT NOT NULL DEFAULT 0;
