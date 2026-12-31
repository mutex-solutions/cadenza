-- name: AppendEvent :one
INSERT INTO events (owner_id, kind, thread_id, ref_id, session_id, at)
VALUES (sqlc.arg(owner_id), sqlc.arg(kind), sqlc.arg(thread_id), sqlc.arg(ref_id), sqlc.arg(session_id), sqlc.arg(at))
RETURNING seq;

-- name: AppendEventForAll :many
-- The owner's event, and a row for each other person who can open the artifact
-- now: the conditions are ReachShared's (sharedoriginals.sql). One statement,
-- so an artifact nobody else opens costs no second trip to the database.
INSERT INTO events (owner_id, kind, thread_id, ref_id, session_id, at)
SELECT CAST(sqlc.arg(owner_id) AS TEXT), CAST(sqlc.arg(kind) AS TEXT), CAST(sqlc.arg(thread_id) AS TEXT), CAST(sqlc.arg(ref_id) AS TEXT),
  CAST(sqlc.arg(session_id) AS TEXT), CAST(sqlc.arg(at) AS BIGINT)
UNION ALL
SELECT p.person_id, CAST(sqlc.arg(member_kind) AS TEXT), p.artifact_id, CAST(sqlc.arg(member_ref_id) AS TEXT), '', CAST(sqlc.arg(at) AS BIGINT)
FROM share_people p
JOIN accounts o ON o.id = p.owner_id AND o.suspended_at IS NULL
JOIN accounts m ON m.id = p.person_id AND m.suspended_at IS NULL
WHERE p.artifact_id = CAST(sqlc.arg(thread_id) AS TEXT) AND p.owner_id = CAST(sqlc.arg(owner_id) AS TEXT)
  AND p.owner_id <> p.person_id AND p.state = 'in' AND p.role IN ('view', 'edit')
  AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = p.owner_id AND b.person_id = p.person_id)
  AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = p.person_id AND b.person_id = p.owner_id)
  AND NOT EXISTS (SELECT 1 FROM artifact_takedowns d WHERE d.artifact_id = p.artifact_id)
RETURNING seq, owner_id;

-- name: ListEvents :many
SELECT * FROM events WHERE owner_id = sqlc.arg(owner_id) AND seq > sqlc.arg(after_seq) ORDER BY seq LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: ListEventsAfter :many
SELECT * FROM events WHERE seq > sqlc.arg(after_seq) ORDER BY seq LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: OldestEventSeq :one
-- After expiry, the first number we can replay is just past the last
-- expired change, even when the account has no events left.
SELECT CAST(COALESCE((SELECT CAST(value AS BIGINT) + 1 FROM settings WHERE key = 'pruned:' || CAST(sqlc.arg(owner_id) AS TEXT)),
  MIN(seq), 0) AS BIGINT) AS oldest FROM events WHERE owner_id = sqlc.arg(owner_id);

-- name: LatestEventSeq :one
SELECT CAST(COALESCE(MAX(seq), (SELECT CAST(value AS BIGINT) FROM settings WHERE key = 'pruned:' || CAST(sqlc.arg(owner_id) AS TEXT)),
  0) AS BIGINT) AS latest FROM events WHERE owner_id = sqlc.arg(owner_id);

-- name: MaxEventSeq :one
SELECT CAST(COALESCE(MAX(n), 0) AS BIGINT) AS latest FROM (
  SELECT MAX(seq) AS n FROM events
  UNION ALL SELECT MAX(CAST(value AS BIGINT)) AS n FROM settings WHERE key LIKE 'pruned:%'
) AS cursors;

-- name: StatusChangesBetween :one
-- Counts the thread's status changes between two of its replies, the later
-- one's own included; 0 when the events of either are gone.
SELECT CAST(COUNT(*) AS BIGINT) FROM events
WHERE events.owner_id = sqlc.arg(owner_id) AND events.thread_id = sqlc.arg(thread_id) AND events.kind IN ('thread.status', 'thread.ready')
  AND events.seq > (SELECT a.seq FROM events a WHERE a.owner_id = sqlc.arg(owner_id) AND a.thread_id = sqlc.arg(thread_id)
    AND a.kind = 'reply.added' AND a.ref_id = sqlc.arg(earlier_id))
  AND events.seq < (SELECT b.seq FROM events b WHERE b.owner_id = sqlc.arg(owner_id) AND b.thread_id = sqlc.arg(thread_id)
    AND b.kind = 'reply.added' AND b.ref_id = sqlc.arg(later_id));

-- name: RememberExpiredEvents :exec
INSERT INTO settings (key, value)
SELECT 'pruned:' || owner_id, CAST(MAX(seq) AS TEXT) FROM events WHERE at < sqlc.arg(before) GROUP BY owner_id
ON CONFLICT (key) DO UPDATE SET value = excluded.value WHERE CAST(settings.value AS BIGINT) < CAST(excluded.value AS BIGINT);

-- name: DeleteEventsBefore :execrows
DELETE FROM events WHERE at < sqlc.arg(before);

-- name: GetFile :one
SELECT * FROM files WHERE owner_id = sqlc.arg(owner_id) AND sha256 = sqlc.arg(sha256);

-- name: SaveFile :execrows
INSERT INTO files (owner_id, sha256, size, type, name, created_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(sha256), sqlc.arg(size), sqlc.arg(type), sqlc.arg(name), sqlc.arg(created_at))
ON CONFLICT (owner_id, sha256) DO NOTHING;

-- name: RecordUpload :exec
INSERT INTO file_uploads (owner_id, sha256, session_id, created_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(sha256), sqlc.arg(session_id), sqlc.arg(created_at))
ON CONFLICT (owner_id, sha256, session_id) DO NOTHING;

-- name: FileUse :one
-- A stored file's size, and how many times the session is its uploader (0 or 1).
SELECT f.size, CAST((SELECT COUNT(*) FROM file_uploads u
    WHERE u.owner_id = f.owner_id AND u.sha256 = f.sha256 AND u.session_id = sqlc.arg(session_id)) AS BIGINT) AS mine
FROM files f WHERE f.owner_id = sqlc.arg(owner_id) AND f.sha256 = sqlc.arg(sha256);

-- name: GrantUpload :exec
INSERT INTO upload_grants (owner_id, sha256, upload_id, session_id, size, created_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(sha256), sqlc.arg(upload_id), sqlc.arg(session_id), sqlc.arg(size), sqlc.arg(created_at));

-- name: DeleteUploadGrantsBefore :execrows
DELETE FROM upload_grants WHERE owner_id = sqlc.arg(owner_id) AND created_at < sqlc.arg(before);

-- name: OwnersWithUploadGrantsBefore :many
SELECT DISTINCT owner_id FROM upload_grants WHERE created_at < sqlc.arg(before);

-- name: UploadGrantTime :one
-- When the owner's upload that has skip newer ones was handed out.
SELECT created_at FROM upload_grants
WHERE owner_id = sqlc.arg(owner_id) AND created_at >= sqlc.arg(since)
ORDER BY created_at DESC LIMIT 1 OFFSET CAST(sqlc.arg(skip) AS BIGINT);

-- name: ListUploadGrants :many
SELECT size, upload_id, session_id FROM upload_grants
WHERE owner_id = sqlc.arg(owner_id) AND sha256 = sqlc.arg(sha256) AND created_at >= sqlc.arg(since)
ORDER BY created_at DESC, upload_id;

-- name: OpenUploads :one
-- How many uploads of a file anybody was handed since and has not used up.
SELECT CAST(COUNT(*) AS BIGINT) FROM upload_grants WHERE sha256 = sqlc.arg(sha256) AND created_at >= sqlc.arg(since);

-- name: UnfinishedBytes :one
-- The size of the files handed out since and not on record, each file once.
SELECT CAST(COALESCE(SUM(u.size), 0) AS BIGINT) AS bytes FROM (
  SELECT g.sha256, MAX(g.size) AS size FROM upload_grants g
  WHERE g.owner_id = sqlc.arg(owner_id) AND g.created_at >= sqlc.arg(since)
    AND NOT EXISTS (SELECT 1 FROM files f WHERE f.owner_id = g.owner_id AND f.sha256 = g.sha256)
  GROUP BY g.sha256
) u;

-- name: GrantedBytes :one
-- The size of every upload handed out since and not used up.
SELECT CAST(COALESCE(SUM(size), 0) AS BIGINT) AS bytes FROM upload_grants
WHERE owner_id = sqlc.arg(owner_id) AND created_at >= sqlc.arg(since);

-- name: ConsumeUploadGrant :exec
DELETE FROM upload_grants
WHERE owner_id = sqlc.arg(owner_id) AND sha256 = sqlc.arg(sha256) AND upload_id = sqlc.arg(upload_id);

-- name: CreateTemplate :exec
INSERT INTO templates (owner_id, name, version, source, definition, created_at, blocks)
VALUES (sqlc.arg(owner_id), sqlc.arg(name), sqlc.arg(version), sqlc.arg(source), sqlc.arg(definition), sqlc.arg(created_at), sqlc.arg(blocks));

-- name: GetTemplate :one
SELECT * FROM templates WHERE owner_id = sqlc.arg(owner_id) AND name = sqlc.arg(name) AND version = sqlc.arg(version);

-- name: LatestTemplate :one
SELECT * FROM templates WHERE owner_id = sqlc.arg(owner_id) AND name = sqlc.arg(name) ORDER BY version DESC LIMIT 1;

-- name: ListLatestTemplates :many
SELECT t.* FROM templates t
WHERE t.owner_id = sqlc.arg(owner_id)
  AND t.version = (SELECT MAX(t2.version) FROM templates t2 WHERE t2.owner_id = t.owner_id AND t2.name = t.name)
ORDER BY t.name;

-- name: CreateDevice :exec
INSERT INTO devices (id, owner_id, provider, token, name, created_at, last_ok_at, disabled_at, signin_ref, keys)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(provider), sqlc.arg(token), sqlc.arg(name), sqlc.arg(created_at),
  sqlc.arg(last_ok_at), sqlc.narg(disabled_at), sqlc.arg(signin_ref), sqlc.arg(keys));

-- name: GetDevice :one
SELECT * FROM devices WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: GetDeviceByToken :one
SELECT * FROM devices WHERE owner_id = sqlc.arg(owner_id) AND provider = sqlc.arg(provider) AND token = sqlc.arg(token);

-- Each change to a device writes only its own columns, so a push that read
-- the device before it was removed can't turn it on again.

-- name: EnableDevice :exec
UPDATE devices SET name = sqlc.arg(name), signin_ref = sqlc.arg(signin_ref), keys = sqlc.arg(keys), disabled_at = NULL
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: DisableDevice :exec
UPDATE devices SET disabled_at = sqlc.arg(disabled_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND disabled_at IS NULL;

-- name: DisableSignInDevice :exec
UPDATE devices SET disabled_at = sqlc.arg(disabled_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND signin_ref = sqlc.arg(signin_ref) AND disabled_at IS NULL;

-- name: MarkDeviceReached :exec
UPDATE devices SET last_ok_at = sqlc.arg(last_ok_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND disabled_at IS NULL;

-- name: SetDeviceBadgeOthers :execrows
UPDATE devices SET badge_others = sqlc.arg(badge_others)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND disabled_at IS NULL;

-- name: ListActiveDevices :many
SELECT * FROM devices WHERE owner_id = sqlc.arg(owner_id) AND disabled_at IS NULL ORDER BY created_at;

-- name: PruneDevices :exec
-- Of the devices an account turned off, only the latest stay.
DELETE FROM devices WHERE devices.owner_id = sqlc.arg(owner_id) AND devices.disabled_at IS NOT NULL AND devices.id NOT IN (
  SELECT d.id FROM devices d WHERE d.owner_id = sqlc.arg(owner_id) AND d.disabled_at IS NOT NULL
  ORDER BY d.disabled_at DESC, d.id LIMIT CAST(sqlc.arg(keep) AS BIGINT));

-- name: CreateNotification :exec
INSERT INTO notifications (id, owner_id, device_id, provider, title, body, thread_id, status, error, created_at, kind, due_at)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(device_id), sqlc.arg(provider), sqlc.arg(title), sqlc.arg(body),
  sqlc.arg(thread_id), sqlc.arg(status), sqlc.arg(error), sqlc.arg(created_at), sqlc.arg(kind), sqlc.arg(due_at));

-- name: GetNotifySettings :one
SELECT settings FROM notify_settings WHERE owner_id = sqlc.arg(owner_id);

-- name: SaveNotifySettings :exec
INSERT INTO notify_settings (owner_id, settings, updated_at) VALUES (sqlc.arg(owner_id), sqlc.arg(settings), sqlc.arg(updated_at))
ON CONFLICT (owner_id) DO UPDATE SET settings = excluded.settings, updated_at = excluded.updated_at;

-- name: ClaimNotifiedEvent :execrows
INSERT INTO notified_events (owner_id, event_seq, created_at) VALUES (sqlc.arg(owner_id), sqlc.arg(event_seq), sqlc.arg(created_at))
ON CONFLICT (owner_id, event_seq) DO NOTHING;

-- name: PruneNotifiedEvents :exec
DELETE FROM notified_events WHERE created_at < sqlc.arg(before);

-- name: ListHeldOwners :many
SELECT DISTINCT owner_id FROM notifications WHERE status IN ('held', 'summarizing', 'delivered') ORDER BY owner_id;

-- name: CountHeldNotifications :one
SELECT CAST(COUNT(*) AS BIGINT) FROM notifications WHERE owner_id = sqlc.arg(owner_id) AND status = 'held';

-- name: DropClosedClaimed :execrows
-- Check the fixed batch after claiming, so nothing new can join unchecked.
-- Keep non-artifact messages and the recipient's own work (even if deleted).
-- For other people's work require current access, exactly as in ReachShared.
-- A question of archived work waits for nobody, as Needs you has it.
DELETE FROM notifications
WHERE notifications.owner_id = sqlc.arg(owner_id) AND notifications.status = 'summarizing' AND notifications.thread_id <> ''
  AND (
  -- A held row has no device. For questions its device slot holds the
  -- question reference, including the first question of a set.
  (notifications.device_id <> '' AND NOT EXISTS (
    SELECT 1 FROM questions q WHERE q.id = notifications.device_id AND q.thread_id = notifications.thread_id
      AND (q.status = 'open' OR (q.ordinal > 0 AND EXISTS (
        SELECT 1 FROM questions sibling WHERE sibling.post_id = q.post_id AND sibling.session_id = q.session_id
          AND sibling.ordinal > 0 AND sibling.status = 'open')))))
  OR (notifications.device_id <> '' AND EXISTS (
    SELECT 1 FROM threads t WHERE t.id = notifications.thread_id AND t.status = 'archived'))
  OR (NOT EXISTS (SELECT 1 FROM threads t WHERE t.id = notifications.thread_id AND t.owner_id = notifications.owner_id)
  AND NOT EXISTS (SELECT 1 FROM deleted_artifacts d WHERE d.artifact_id = notifications.thread_id AND d.owner_id = notifications.owner_id)
  AND NOT EXISTS (
    SELECT 1 FROM share_people p
    JOIN threads t ON t.id = p.artifact_id AND t.owner_id = p.owner_id
    JOIN accounts o ON o.id = p.owner_id AND o.suspended_at IS NULL
    JOIN accounts m ON m.id = p.person_id AND m.suspended_at IS NULL
    WHERE p.artifact_id = notifications.thread_id AND p.person_id = notifications.owner_id
      AND p.owner_id <> p.person_id AND p.state = 'in' AND p.role IN ('view', 'edit')
      AND (notifications.device_id = '' OR p.role = 'edit')
      AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = p.owner_id AND b.person_id = p.person_id)
      AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = p.person_id AND b.person_id = p.owner_id)
      AND NOT EXISTS (SELECT 1 FROM artifact_takedowns d WHERE d.artifact_id = p.artifact_id))));

-- name: ClaimedAbout :many
-- The claimed notifications that say in a suffix of their id what they are about.
SELECT id, thread_id FROM notifications
WHERE owner_id = sqlc.arg(owner_id) AND status = 'summarizing' AND id LIKE '%:%' ORDER BY created_at, id;

-- name: DropClaimed :execrows
DELETE FROM notifications WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND status = 'summarizing';

-- name: ClaimHeldNotifications :execrows
UPDATE notifications SET status = 'summarizing' WHERE owner_id = sqlc.arg(owner_id) AND status = 'held';

-- name: DeliverHeldNotifications :execrows
-- Marks a sent summary's claimed rows delivered; status summarizing alone is
-- a pending claim and is unclaimed for retry if the server stops.
UPDATE notifications SET status = 'delivered' WHERE owner_id = sqlc.arg(owner_id) AND status = 'summarizing';

-- name: FinishHeldNotifications :execrows
UPDATE notifications SET status = 'summarized' WHERE owner_id = sqlc.arg(owner_id) AND status = 'delivered';

-- name: UnclaimHeldNotifications :exec
UPDATE notifications SET status = 'held' WHERE owner_id = sqlc.arg(owner_id) AND status = 'summarizing';

-- name: ListNotifications :many
SELECT * FROM notifications WHERE owner_id = sqlc.arg(owner_id) ORDER BY created_at DESC, id DESC LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: LastDueForThread :one
SELECT CAST(COALESCE(MAX(CASE WHEN due_at > 0 THEN due_at ELSE created_at END), 0) AS BIGINT) AS last_at FROM notifications
WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id) AND status = 'sent'
  AND (kind = sqlc.arg(kind) OR sqlc.arg(kind) = '');

-- name: LastFailedNotificationForDevice :one
SELECT CAST(COALESCE(MAX(created_at), 0) AS BIGINT) AS last_at FROM notifications
WHERE owner_id = sqlc.arg(owner_id) AND device_id = sqlc.arg(device_id) AND kind = sqlc.arg(kind) AND status = 'failed';

-- name: GetSetting :one
SELECT value FROM settings WHERE key = sqlc.arg(key);

-- name: SetSettingOnce :exec
INSERT INTO settings (key, value) VALUES (sqlc.arg(key), sqlc.arg(value)) ON CONFLICT (key) DO NOTHING;

-- name: SetSetting :exec
INSERT INTO settings (key, value) VALUES (sqlc.arg(key), sqlc.arg(value))
ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: AnsweredSincePost :one
-- A reply's sequence is its owner's event. Use event order even for posts
-- and replies made in the same millisecond, including an editor's answer.
SELECT CAST(CASE WHEN EXISTS (
  SELECT 1 FROM replies r
  WHERE r.thread_id = sqlc.arg(thread_id) AND r.seq < sqlc.arg(post_seq)
    AND COALESCE(NULLIF(r.author_id, ''), r.owner_id) = sqlc.arg(recipient)
    AND r.kind IN ('answer', 'verdict') AND NOT r.skipped
    AND r.seq > COALESCE((SELECT MAX(e.seq) FROM events e WHERE e.owner_id = sqlc.arg(recipient)
      AND e.thread_id = sqlc.arg(thread_id) AND e.kind = 'post.added' AND e.seq < sqlc.arg(post_seq)), 0)
) THEN 1 ELSE 0 END AS BIGINT) AS answered;

-- name: EndQuestionRetries :exec
UPDATE notifications SET status = 'failed' WHERE status = 'retry' AND created_at < sqlc.arg(before);

-- name: PendingQuestionRetries :many
-- Each account's oldest first, then each one's second, so the accounts take
-- turns however many one of them has.
SELECT r.id, r.owner_id, r.device_id, r.thread_id, r.created_at, r.due_at FROM (
  SELECT n.id, n.owner_id, n.device_id, n.thread_id, n.created_at, n.due_at,
    ROW_NUMBER() OVER (PARTITION BY n.owner_id ORDER BY n.created_at, n.id) AS nth
  FROM notifications n WHERE n.status = 'retry' AND n.created_at <= sqlc.arg(before)) r
WHERE r.nth <= CAST(sqlc.arg(per_owner) AS BIGINT)
ORDER BY r.nth, r.created_at, r.id LIMIT 256;

-- name: TakeQuestionRetry :execrows
UPDATE notifications SET status = 'failed' WHERE id = sqlc.arg(id) AND status = 'retry';
