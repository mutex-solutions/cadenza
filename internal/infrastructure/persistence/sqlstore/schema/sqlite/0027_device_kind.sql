-- What kind of client a Local mode device is, "phone" or "browser", so
-- Settings can group Clients. Empty for older rows. Keep in step with
-- schema/postgres/0027_device_kind.sql.
ALTER TABLE device_requests ADD COLUMN kind TEXT NOT NULL DEFAULT '';
ALTER TABLE trusted_devices ADD COLUMN kind TEXT NOT NULL DEFAULT '';
