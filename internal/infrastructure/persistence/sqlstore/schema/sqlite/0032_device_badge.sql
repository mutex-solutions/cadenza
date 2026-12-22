-- A phone's app icon badge counts what needs the owner on every source it
-- uses, but each source knows only its own count: the phone tells each one
-- what its other sources had when it last looked, and a push's badge is this
-- source's count plus that. Keep in step with
-- schema/postgres/0032_device_badge.sql.
ALTER TABLE devices ADD COLUMN badge_others BIGINT NOT NULL DEFAULT 0;
