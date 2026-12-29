-- Who reported a copy or an account, so that two people's reports about the
-- same thing stay two. Empty: a visitor, or a report from before this was kept.
-- Keep in step with schema/postgres/0081_report_reporter.sql.
ALTER TABLE account_reports ADD COLUMN reporter_id TEXT NOT NULL DEFAULT '';

-- The replies one send brought, found without reading the artifact's others.
CREATE INDEX replies_send ON replies (thread_id, send_id) WHERE send_id <> '';
