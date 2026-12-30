-- NULL predates the snapshot. An empty owner means the address was unknown.
ALTER TABLE reports ADD COLUMN page_owner TEXT;
