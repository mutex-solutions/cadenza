-- name: CreateReport :exec
INSERT INTO reports (id, reason, path, name, email, details, signature, status, created_at,
  shown_title, shown_summary, shown_version, shown_at, seen_version)
VALUES (sqlc.arg(id), sqlc.arg(reason), sqlc.arg(path), sqlc.arg(name), sqlc.arg(email), sqlc.arg(details),
  sqlc.arg(signature), sqlc.arg(status), sqlc.arg(created_at),
  sqlc.arg(shown_title), sqlc.arg(shown_summary), sqlc.arg(shown_version), sqlc.arg(shown_at), sqlc.arg(seen_version));

-- name: GetReport :one
SELECT * FROM reports WHERE id = sqlc.arg(id);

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

-- name: ListReports :many
SELECT id, reason, path, name, email, details, signature, status, note, created_at, decided_at,
  counter_name, counter_email, counter_address, counter_details, counter_signature, counter_at, restore_after,
  shown_title, CAST(substr(shown_summary, 1, 5001) AS TEXT) AS shown_summary, shown_version, shown_at, seen_version
FROM reports ORDER BY created_at DESC, id DESC LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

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
