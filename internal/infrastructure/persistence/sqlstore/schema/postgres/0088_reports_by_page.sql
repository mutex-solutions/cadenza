-- Find open reports about a page or about links that showed nothing.
ALTER TABLE reports ADD COLUMN page_start TEXT NOT NULL GENERATED ALWAYS AS (substr(path, 1, least(100,
  strpos(substr(path, 2), '/') + strpos(substr(path || '/', strpos(substr(path, 2), '/') + 2), '/')))) STORED;
CREATE INDEX reports_open_page ON reports (page_start, created_at) WHERE status = 'received';
CREATE INDEX reports_open_missing ON reports (shown_version, shown_at, created_at) WHERE status = 'received';
