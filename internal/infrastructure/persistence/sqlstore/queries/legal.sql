-- name: ReportWithText :many
-- The first report that keeps the text of this version of the page, if it is
-- the same text. Only that one report's text is compared.
SELECT f.id FROM (
  SELECT id, shown_summary FROM reports
  WHERE text_from = '' AND shown_version > 0 AND page_start = substr(CAST(sqlc.arg(page) AS TEXT), 1, 100)
    AND shown_version = CAST(sqlc.arg(shown_version) AS BIGINT) AND shown_at = CAST(sqlc.arg(shown_at) AS BIGINT)
  ORDER BY created_at, id LIMIT 1
) f WHERE f.shown_summary = CAST(sqlc.arg(shown_summary) AS TEXT);

-- name: CreateReport :exec
INSERT INTO reports (id, reason, path, name, email, details, signature, status, created_at,
  shown_title, shown_summary, shown_version, shown_at, seen_version, text_from, page_owner)
VALUES (sqlc.arg(id), sqlc.arg(reason), sqlc.arg(path), sqlc.arg(name), sqlc.arg(email), sqlc.arg(details),
  sqlc.arg(signature), sqlc.arg(status), sqlc.arg(created_at),
  sqlc.arg(shown_title), sqlc.arg(shown_summary), sqlc.arg(shown_version), sqlc.arg(shown_at), sqlc.arg(seen_version), sqlc.arg(text_from), sqlc.narg(page_owner));

-- name: GetReport :one
-- first_text is the page's text when an earlier report keeps it (text_from).
SELECT sqlc.embed(r), CAST(COALESCE((SELECT f.shown_summary FROM reports f WHERE f.id = r.text_from), '') AS TEXT) AS first_text,
  CAST(COALESCE((SELECT l.value FROM settings l WHERE l.key = 'counter_notice:' || r.id), '') AS TEXT) AS counter_link
FROM reports r WHERE r.id = sqlc.arg(id);

-- name: UpdateReport :execrows
UPDATE reports SET status = sqlc.arg(status), note = sqlc.arg(note), decided_at = sqlc.narg(decided_at),
  counter_name = sqlc.arg(counter_name), counter_email = sqlc.arg(counter_email),
  counter_address = sqlc.arg(counter_address), counter_details = sqlc.arg(counter_details),
  counter_signature = sqlc.arg(counter_signature), counter_at = sqlc.narg(counter_at),
  restore_after = sqlc.narg(restore_after)
WHERE id = sqlc.arg(id) AND status = sqlc.arg(from_status);

-- name: MoveReports :exec
-- The reports about a page and its files follow it to its new address.
UPDATE reports SET path = CAST(sqlc.arg(to_path) AS TEXT) || substr(path, length(CAST(sqlc.arg(from_path) AS TEXT)) + 1)
WHERE path = CAST(sqlc.arg(from_path) AS TEXT)
  OR substr(path, 1, length(CAST(sqlc.arg(from_path) AS TEXT)) + 1) = CAST(sqlc.arg(from_path) AS TEXT) || '/';

-- name: OpenReportsOf :many
-- The undecided reports about a page and its files, newest first. Pages of
-- very long addresses can start the same, so the path is compared too.
SELECT id FROM reports
WHERE status = 'received' AND page_start = substr(CAST(sqlc.arg(page) AS TEXT), 1, 100) AND (path = CAST(sqlc.arg(page) AS TEXT)
  OR substr(path, 1, length(CAST(sqlc.arg(page) AS TEXT)) + 1) = CAST(sqlc.arg(page) AS TEXT) || '/')
ORDER BY created_at DESC, id DESC LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: CountOpenNotices :one
-- The undecided legal notices about a page and its files (legal.IsNotice).
SELECT COUNT(*) FROM reports
WHERE status = 'received' AND reason IN ('copyright', 'illegal')
  AND page_start = substr(CAST(sqlc.arg(page) AS TEXT), 1, 100) AND (path = CAST(sqlc.arg(page) AS TEXT)
  OR substr(path, 1, length(CAST(sqlc.arg(page) AS TEXT)) + 1) = CAST(sqlc.arg(page) AS TEXT) || '/');

-- name: CountOnReport :execrows
-- An undecided report has no note of a decision: there the note holds how
-- many further reports were counted on it.
UPDATE reports SET note = CAST(CAST(CASE WHEN note = '' THEN '0' ELSE note END AS BIGINT) + 1 AS TEXT)
WHERE id = sqlc.arg(id) AND status = 'received';

-- name: MissingReports :many
-- The undecided reports about private links that showed nothing when they
-- arrived: legal notices (legal.IsNotice) last, each oldest first.
SELECT id, reason, path, created_at FROM reports
WHERE status = 'received' AND shown_version = 0 AND shown_at = 0 AND substr(path, 1, 3) = '/s/'
ORDER BY CASE WHEN reason IN ('copyright', 'illegal') THEN 1 ELSE 0 END, created_at, id LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: CountMissingReports :one
SELECT COUNT(*) FROM (
  SELECT id FROM reports WHERE status = 'received' AND shown_version = 0 AND shown_at = 0 AND substr(path, 1, 3) = '/s/'
  LIMIT CAST(sqlc.arg(row_limit) AS BIGINT)
) m;

-- name: MissingReportsAfter :many
-- The next of them after one of them, of any reason, oldest first.
SELECT id, reason, path, created_at FROM reports
WHERE status = 'received' AND shown_version = 0 AND shown_at = 0 AND substr(path, 1, 3) = '/s/'
  AND created_at >= CAST(sqlc.arg(after_at) AS BIGINT)
  AND (created_at > CAST(sqlc.arg(after_at) AS BIGINT) OR id > CAST(sqlc.arg(after_id) AS TEXT))
ORDER BY created_at, id LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: ReportShows :exec
-- The address of one of them shows something by now. shown_version stays 0:
-- nobody knows what was there when the report arrived.
UPDATE reports SET path = sqlc.arg(path), shown_at = sqlc.arg(shown_at) WHERE id = sqlc.arg(id)
  AND status = 'received' AND shown_version = 0 AND shown_at = 0 AND substr(path, 1, 3) = '/s/';

-- name: DropMissingReport :execrows
DELETE FROM reports WHERE id = sqlc.arg(id)
  AND status = 'received' AND shown_version = 0 AND shown_at = 0 AND substr(path, 1, 3) = '/s/';

-- name: ListReports :many
-- One page: undecided legal notices first, then the other undecided reports,
-- then counter-notices, then what else is down, then the decided ones, each
-- newest first. The page is picked before its texts are read. The totals cover
-- every page.
SELECT r.id, r.reason, r.path, r.name, r.email, r.details, r.signature, r.status, r.note, r.created_at, r.decided_at,
  r.counter_name, r.counter_email, r.counter_address, r.counter_details, r.counter_signature, r.counter_at, r.restore_after,
  r.page_owner, r.shown_title, CAST(substr(COALESCE((SELECT f.shown_summary FROM reports f WHERE f.id = r.text_from), r.shown_summary), 1, 5001) AS TEXT) AS shown_summary, r.shown_version, r.shown_at, r.seen_version,
  CAST(COALESCE((SELECT l.value FROM settings l WHERE l.key = 'counter_notice:' || r.id), '') AS TEXT) AS counter_link,
  CAST(p.place AS BIGINT) AS place,
  (SELECT COUNT(*) FROM reports w WHERE w.status IN ('received', 'countered', 'disabled')) AS pending,
  (SELECT COUNT(*) FROM reports d WHERE d.status IN ('rejected', 'restored', 'upheld')) AS decided
FROM (
  SELECT q.id, q.place FROM (
    SELECT id, created_at,
      CASE WHEN status = 'received' AND reason IN ('copyright', 'illegal') THEN 1 WHEN status = 'received' THEN 2
        WHEN status = 'countered' THEN 3 WHEN status = 'disabled' THEN 4 ELSE 5 END AS place
    FROM reports
  ) q
  WHERE q.place > CAST(sqlc.arg(after_place) AS BIGINT)
    OR (q.place = CAST(sqlc.arg(after_place) AS BIGINT) AND (q.created_at < CAST(sqlc.arg(after_at) AS BIGINT)
      OR (q.created_at = CAST(sqlc.arg(after_at) AS BIGINT) AND q.id < CAST(sqlc.arg(after_id) AS TEXT))))
  ORDER BY q.place, q.created_at DESC, q.id DESC LIMIT CAST(sqlc.arg(row_limit) AS BIGINT)
) p JOIN reports r ON r.id = p.id
ORDER BY p.place, r.created_at DESC, r.id DESC;

-- name: DisablingReports :many
SELECT id, path, status FROM reports WHERE status IN ('disabled', 'countered', 'upheld');

-- name: CountReports :one
SELECT
  CAST(COALESCE(SUM(CASE WHEN status = 'received' THEN 1 ELSE 0 END), 0) AS BIGINT) AS open,
  CAST(COALESCE(SUM(CASE WHEN status = 'countered' AND restore_after <= sqlc.arg(now) THEN 1 ELSE 0 END), 0) AS BIGINT) AS restore_due
FROM reports WHERE status IN ('received', 'countered');

-- name: AcceptTerms :exec
INSERT INTO terms_acceptances (subject, version, accepted_at)
VALUES (sqlc.arg(subject), sqlc.arg(version), sqlc.arg(accepted_at))
ON CONFLICT (subject, version) DO NOTHING;

-- name: AcceptedTerms :one
SELECT version, accepted_at FROM terms_acceptances WHERE subject = sqlc.arg(subject)
ORDER BY accepted_at DESC, version DESC LIMIT 1;
