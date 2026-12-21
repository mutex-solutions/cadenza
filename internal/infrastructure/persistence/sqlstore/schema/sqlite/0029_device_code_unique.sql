-- A device code names one request while it can still be approved or
-- collected, so typing it can never reach someone else's device. Older
-- duplicates (the newest of them won before) are cancelled first.
-- Keep in step with schema/postgres/0029_device_code_unique.sql.
UPDATE device_requests SET status = 'cancelled'
WHERE status IN ('pending', 'approved') AND EXISTS (
  SELECT 1 FROM device_requests newer
  WHERE newer.code = device_requests.code AND newer.status IN ('pending', 'approved')
    AND (newer.created_at > device_requests.created_at
      OR (newer.created_at = device_requests.created_at AND newer.id > device_requests.id)));
CREATE UNIQUE INDEX device_requests_live_code ON device_requests (code) WHERE status IN ('pending', 'approved');
