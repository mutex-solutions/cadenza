-- Approving a phone or browser by its code, in Local and Public mode.
-- install_hash is a hash of the random id the phone or browser keeps, never
-- the id itself: a new request from the same install replaces its older one,
-- and a new approval replaces the older device, so retrying leaves no
-- duplicates. kind is "phone" or "browser"; location is the address that
-- asked. approved_by is the signed-in device that approved it in Public
-- mode, kept on the sign-in it made. Empty for older rows.
-- Keep in step with schema/postgres/0027_device_install.sql.
ALTER TABLE device_requests ADD COLUMN install_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE device_requests ADD COLUMN kind TEXT NOT NULL DEFAULT '';
ALTER TABLE device_requests ADD COLUMN location TEXT NOT NULL DEFAULT '';
ALTER TABLE device_requests ADD COLUMN approved_by TEXT NOT NULL DEFAULT '';
ALTER TABLE trusted_devices ADD COLUMN install_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE signin_devices ADD COLUMN approved_by TEXT NOT NULL DEFAULT '';
CREATE INDEX device_requests_install ON device_requests (install_hash, status);
CREATE INDEX device_requests_expires ON device_requests (expires_at);
